/**
 * DanmakuLayer —— Canvas 2D 弹幕渲染层(自研,不依赖第三方弹幕库)。
 *
 * 消费统一 DanmakuStream(订阅即开始,全量或增量由实现方定),内部按 timeMs 分流:
 *   - 有 timeMs(VOD 视频弹幕):累积到全量池,按 currentTime×1000 时间窗口发射
 *     (暂停冻结;seek 回跳重置发射起点,已发射不重发);
 *   - 无 timeMs(live 直播聊天):实时增量直接发射(不受暂停影响)。
 * 渲染:requestAnimationFrame 自绘循环,不随 React 每帧重渲染。
 * mode 分支:1/2/3/6 滚动(右→左),4 底 / 5 顶 静态居中停留。
 */

import type { DanmakuItem, DanmakuStream } from "../types.ts"
import { useEffect, useRef, useState } from "react"

import type { MediaClock } from "../hooks/mediaClock.ts"
import { log } from "../log/index.ts"

const FONT = '"Microsoft YaHei","PingFang SC","Noto Sans CJK SC",sans-serif'
const FONT_SIZE = 22
const LINE_HEIGHT = FONT_SIZE * 1.35
/** 滚动弹幕从右到左全程时长,ms。 */
const SCROLL_MS = 6000
/** 顶/底静态停留时长,ms。 */
const STATIC_MS = 4000
/** VOD 预取提前量,ms(提前进入右边缘,避免时间点到了才闪现)。 */
const PRE_MS = 500
/** 同 lane 弹幕间的最小右端间隔,px。 */
const LANE_GAP = 24
/** seek 回跳阈值,ms(超过则重置 VOD 发射起点,防跳过未看区域弹幕丢失)。 */
const SEEK_RESET_MS = 5000
/** 直播后台静置超过该时长后主动退订弹幕流(释放 Go 侧 WS/解码),切回激活自动重连。 */
const LIVE_IDLE_UNSUB_MS = 15_000

interface Active {
  item: DanmakuItem
  born: number
  x: number
  lane: number
  width: number
  speed: number
  /** true = 静态(顶/底),false = 滚动。 */
  isStatic: boolean
}

/** 滚动 lane 状态:该 lane 最后一条弹幕的右端位置。 */
type Lanes = number[]

/** 顶/底弹幕固定 lane(顶=顶部第 0 条,底=最末条)。 */
function staticLaneOf(mode: number, laneCount: number): number {
  return mode === 4 ? Math.max(0, laneCount - 1) : 0
}

/** 创建活跃弹幕:测宽 + 分配 lane + 定速(滚动)。 */
function mkActive(item: DanmakuItem, ctx: CanvasRenderingContext2D, w: number, lanes: Lanes, now: number): Active {
  ctx.font = `${FONT_SIZE}px ${FONT}`
  const width = ctx.measureText(item.text).width
  const mode = item.mode ?? 1
  const isStatic = mode === 4 || mode === 5
  if (isStatic) {
    return { item, born: now, x: 0, lane: staticLaneOf(mode, lanes.length), width, speed: 0, isStatic }
  }
  // 滚动:找「右端最小」的 lane(最空)。
  let best = 0
  let bestRight = Infinity
  for (let i = 0; i < lanes.length; i++) {
    const r = lanes[i] ?? -Infinity
    if (r < bestRight) {
      bestRight = r
      best = i
    }
  }
  const lastRight = lanes[best] ?? -Infinity
  // 从右边缘进入;若 lane 被占用(上一条未滚出)则紧跟其后。
  const x = Math.max(w, lastRight + LANE_GAP)
  lanes[best] = x + width
  return { item, born: now, x, lane: best, width, speed: (w + width + LANE_GAP) / (SCROLL_MS / 1000), isStatic }
}

export function DanmakuLayer({
  danmaku,
  clock,
  live,
  paused,
  suspended = false,
}: {
  /** 弹幕流(随 resolve 结果附带,已探测;无弹幕平台不传,不渲染层)。 */
  danmaku?: DanmakuStream
  /** 播放时钟(热字段外部 store):VOD 窗口发射按订阅推进,不触发 React 渲染。 */
  clock: MediaClock
  /** 媒体是否直播(决定暂停冻结:点播暂停弹幕停,直播暂停聊天照收)。 */
  live: boolean
  paused: boolean
  /** 非激活 tab 挂起:暂停 Canvas 渲染与发射,直播超 15s 自动退订断流。 */
  suspended?: boolean
}) {
  const canvasRef = useRef<HTMLCanvasElement | null>(null)
  const pendingRef = useRef<DanmakuItem[]>([])
  const activeRef = useRef<Active[]>([])
  const lanesRef = useRef<Lanes>([])
  /** VOD 全量池(有 timeMs 的累积,按时间轴发射)。 */
  const vodPoolRef = useRef<DanmakuItem[]>([])
  const spawnedRef = useRef<Set<string>>(new Set())
  const lastTRef = useRef(0)
  /** 首批 VOD 弹幕的最早 timeMs(冷启动网络慢时,这批晚于 currentTime 到达;
   *  窗口下界据此回拨,补发已过去的开头弹幕)。null = 还没收到首批。 */
  const firstBatchRef = useRef<number | null>(null)
  const lastNowRef = useRef(0)
  const pausedRef = useRef(paused)
  pausedRef.current = paused
  const liveRef = useRef(live)
  liveRef.current = live
  const suspendedRef = useRef(suspended)
  suspendedRef.current = suspended
  const wasSuspendedRef = useRef(suspended)
  const [liveDetached, setLiveDetached] = useState(false)

  // 直播后台超过 15s 退订弹幕流(取消 Go 侧 WS/解码),切回激活立即恢复。
  // VOD 点播保持订阅以保留完整 vodPool,避免切回时重复拉取全量文件。
  useEffect(() => {
    if (!live || !suspended) {
      setLiveDetached(false)
      return
    }
    const timer = window.setTimeout(() => setLiveDetached(true), LIVE_IDLE_UNSUB_MS)
    return () => window.clearTimeout(timer)
  }, [live, suspended])

  // 从挂起恢复激活时同步 VOD 发射基线到当前时间,避免把后台经过的整段弹幕一次糊屏。
  useEffect(() => {
    const was = wasSuspendedRef.current
    wasSuspendedRef.current = suspended
    if (was && !suspended) {
      lastTRef.current = clock.state.currentTime * 1000
    }
  }, [suspended, clock])

  // 订阅弹幕流(已探测,直接订阅)。有 timeMs → 累积 vodPool(待时间窗口);
  // 无 timeMs → 直接发射。生命周期(退订)收敛在本层,danmaku 身份由 resolve
  // 结果决定,身份稳定不反复重订阅(直播后台静置断流由 liveDetached 控制)。
  useEffect(() => {
    if (!danmaku || liveDetached) return
    log.danmakuSubscribed()
    const unsub = danmaku((batch) => {
      const vod: DanmakuItem[] = []
      const liveNow: DanmakuItem[] = []
      for (const d of batch) (d.timeMs !== undefined ? vod : liveNow).push(d)
      if (vod.length) {
        if (firstBatchRef.current === null) {
          let minT = Infinity
          for (const d of vod) {
            if (d.timeMs !== undefined && d.timeMs < minT) minT = d.timeMs
          }
          if (Number.isFinite(minT)) firstBatchRef.current = minT
        }
        vodPoolRef.current.push(...vod)
      }
      // 非激活 tab 不积压实时直播弹幕,直接丢弃,避免切回时堆积糊屏。
      if (liveNow.length && !suspendedRef.current) pendingRef.current.push(...liveNow)
    })
    return () => {
      log.danmakuUnsubscribed()
      unsub()
    }
  }, [danmaku, liveDetached])

  // VOD 时间窗口发射(暂停不推进;**任意大幅 seek**重置起点,已发射不重发)。
  //
  // ⚠️ **前跳也必须重置**(曾只判回跳 `t < last - SEEK_RESET_MS`):否则从 0 跳到 20s
  // 会把 [last, 20s] 整段的 pool 弹幕一次性 spawn —— 续播(startAtSec 跳转)/用户拖
  // 进度条都会命中,表现为「一跳一大波弹幕糊屏」。回跳重置会让未来窗口重新填充(已发
  // 过的靠 spawnedRef 去重,不重发);前跳重置只跳过该段,不炸。
  useEffect(() => {
    const spawn = () => {
      if (suspendedRef.current || pausedRef.current) return
      const t = clock.state.currentTime * 1000
      const backwardSeek = t < lastTRef.current - 500
      const forwardJump = t - lastTRef.current > SEEK_RESET_MS
      if (backwardSeek || forwardJump) {
        lastTRef.current = t
        if (!liveRef.current) {
          spawnedRef.current.clear()
          pendingRef.current = []
          activeRef.current = []
          lanesRef.current.fill(-Infinity)
        }
        return
      }
      if (t <= lastTRef.current) return
      // ⚠️ 冷启动补发:首批弹幕晚于 currentTime 到达(视频直链先起播、弹幕网络在途)时,
      // 开头这批的 timeMs ≤ lastT 会被严格 `>start` 永久滤掉 → 开头一段弹幕缺失。
      // 触发条件必须**同时**满足:
      //   - 尚未发射任何条目(spawnedRef.size===0);
      //   - **确实从头起播**(lastT ≤ 1s)——否则续播/前跳(SEEK_RESET 把 lastT 设为 30s、
      //     size 仍为 0)会把 999ms~30s 的历史弹幕一次糊屏(即 SEEK_RESET 要防的「一跳一大波」)。
      const fb = firstBatchRef.current
      const coldStart = spawnedRef.current.size === 0 && lastTRef.current <= 1000 && fb !== null
      const start = coldStart && fb !== null ? Math.min(lastTRef.current, fb - 1) : lastTRef.current
      lastTRef.current = t
      const fresh: DanmakuItem[] = []
      for (const d of vodPoolRef.current) {
        if (d.timeMs === undefined) continue
        // ⚠️ 去重键必须用 `timeMs + 文本`,不能只用 timeMs —— 同一毫秒的多条不同弹幕
        // (热门视频极常见)会被当成重复,只发一条、其余永久丢弃。
        const key = `${d.timeMs}|${d.text}`
        if (d.timeMs > start && d.timeMs <= t + PRE_MS && !spawnedRef.current.has(key)) {
          spawnedRef.current.add(key)
          fresh.push(d)
        }
      }
      if (fresh.length) {
        pendingRef.current.push(...fresh)
      }
    }
    // 订阅外部时钟(4Hz),不经过 React 渲染;挂载即跑一次(暂停时订阅不触发)。
    spawn()
    return clock.subscribe(spawn)
  }, [clock])

  // rAF 主循环:挂起时清屏并彻底停止 requestAnimationFrame,激活时恢复绘制。
  useEffect(() => {
    const canvas = canvasRef.current
    if (!canvas) return
    const ctx = canvas.getContext("2d")
    if (!ctx) return
    if (suspended) {
      pendingRef.current = []
      activeRef.current = []
      lanesRef.current = []
      lastNowRef.current = 0
      ctx.setTransform(1, 0, 0, 1, 0, 0)
      ctx.clearRect(0, 0, canvas.width, canvas.height)
      return
    }
    let raf = 0
    const draw = (now: number) => {
      raf = requestAnimationFrame(draw)
      // DPR + 尺寸同步。⚠️ 尺寸从父容器(与 video 同源)读取,不是 canvas 自身——
      // canvas `absolute inset-0` 无显式宽高时 clientWidth/Height 可能读到异常值,
      // 位图被撑到巨大(rAF 每帧开销暴增 + 盖住视频)。容器尺寸稳定且与 video 区域一致。
      const host = canvas.parentElement
      const w = Math.max(1, Math.round(host?.clientWidth ?? 0))
      const h = Math.max(1, Math.round(host?.clientHeight ?? 0))
      const dpr = window.devicePixelRatio || 1
      const pw = Math.min(Math.round(w * dpr), 4096)
      const ph = Math.min(Math.round(h * dpr), 4096)
      if (canvas.width !== pw || canvas.height !== ph) {
        canvas.width = pw
        canvas.height = ph
      }
      const laneCount = Math.max(1, Math.floor((h * 0.75) / LINE_HEIGHT))
      if (lanesRef.current.length !== laneCount) lanesRef.current = new Array(laneCount).fill(-Infinity)

      // 发射 pending。
      if (pendingRef.current.length) {
        const list = pendingRef.current
        pendingRef.current = []
        for (const item of list) activeRef.current.push(mkActive(item, ctx, w, lanesRef.current, now))
      }

      // 推进 + 移除(点播暂停冻结,直播不停)。
      const frozen = pausedRef.current && !liveRef.current
      const dt = lastNowRef.current ? Math.min((now - lastNowRef.current) / 1000, 0.1) : 0
      lastNowRef.current = now
      const still: Active[] = []
      for (const a of activeRef.current) {
        if (frozen) {
          still.push(a)
        } else if (a.isStatic) {
          if (now - a.born >= STATIC_MS) continue
          still.push(a)
        } else {
          a.x -= a.speed * dt
          if (a.x + a.width < 0) continue
          still.push(a)
        }
      }
      activeRef.current = still

      // ⚠️ **清屏必须在「位图坐标系」下做,且要覆盖到位图最后一行/列。**
      // 旧写法 `setTransform(dpr,…)` + `clearRect(0,0,w,h)` 会**漏掉边缘**:
      // 位图是 `round(w*dpr)`,dpr 非整数时比 `w*dpr` 大 —— 实测 dpr=1.875、w=516 时
      // 位图 968 列而 `516*1.875 = 967.5`,最右那**半列永远清不掉**。白色弹幕从右缘
      // 进入(`x = w`)画进该列后**永久残留** → 播放器右侧一条白竖边
      // (用户描述「弹幕从右侧出现后就会保留右侧白边」)。
      // 先复位变换、按 `canvas.width/height`(位图单位)清,再设回 dpr 缩放绘制。
      ctx.setTransform(1, 0, 0, 1, 0, 0)
      ctx.clearRect(0, 0, canvas.width, canvas.height)
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
      ctx.font = `${FONT_SIZE}px ${FONT}`
      ctx.textBaseline = "middle"
      ctx.strokeStyle = "rgba(0, 0, 0, 0.72)"
      ctx.lineWidth = 2.5
      ctx.lineJoin = "round"
      for (const a of still) {
        ctx.fillStyle = a.item.color ?? "#ffffff"
        const x = a.isStatic ? (w - a.width) / 2 : a.x
        const y = (a.lane + 0.5) * LINE_HEIGHT
        ctx.strokeText(a.item.text, x, y)
        ctx.fillText(a.item.text, x, y)
      }
    }
    raf = requestAnimationFrame(draw)
    return () => {
      cancelAnimationFrame(raf)
      lastNowRef.current = 0
    }
  }, [suspended])

  // 弹幕铺满播放器舞台(不跟随视频黑边)：舞台尺寸就是 canvas 绘制区域。
  return <canvas ref={canvasRef} className="pointer-events-none absolute inset-0 h-full w-full" aria-hidden />
}
