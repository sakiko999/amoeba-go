// xhs 页面表达式(逐字对齐 TS platform-xhs 源码):SSR 等待、风控框、
// 登录判定链与 __INITIAL_STATE__ 用户投影。表达式全部是字面量,不嵌入外部值;
// 投影只回传标量 JSON 字符串(整棵 state 含循环引用,returnByValue 会失败)。

package xhs

// ssrReadyExpr 等 SSR 挂载;登录重定向也算「有结果」,由登录闸门给出可操作错误。
const ssrReadyExpr = `typeof window.__INITIAL_STATE__ !== 'undefined' || location.pathname.startsWith('/login')`

// riskBoxExpr 风控验证框(.fe-verify-box)。
const riskBoxExpr = `!!document.querySelector('.fe-verify-box')`

// loginPageExpr 当前页是否被重定向到登录页(必须同时确认在 xhs origin)。
const loginPageExpr = `location.origin === "https://www.xiaohongshu.com" && location.pathname.startsWith('/login')`

// pageLoggedInExpr 页面 SSR 登录位;null = 读不到(未挂载/导航过渡/结构变化)。
const pageLoggedInExpr = `(() => {
  const u = window.__INITIAL_STATE__?.user;
  const l = u?.loggedIn?._rawValue ?? u?.loggedIn;
  return typeof l === 'boolean' ? l : null;
})()`

// domLoggedInExpr 登录后侧栏有指向自己的「我」入口;匿名页没有。
const domLoggedInExpr = `(() => {
  const a = [...document.querySelectorAll('a[href*="/user/profile/"]')]
    .find((n) => n.textContent && n.textContent.trim() === '我');
  return !!a;
})()`

// clickUserTabExpr 点搜索结果页的「用户」Tab(默认落在「全部」,切换才发
// usersearch 请求)。找不到返回 false;用 dispatchEvent 而非 el.click()。
const clickUserTabExpr = `(() => {
  const nodes = [...document.querySelectorAll('a,div,span,li,button')];
  const el = nodes.find((e) => e.children.length === 0 && /^用户\s*[(（]?[\d.万]*[)）]?$/.test(e.textContent.trim()));
  if (!el) return false;
  el.dispatchEvent(new MouseEvent('click', { bubbles: true, cancelable: true, view: window }));
  return true;
})()`

// ssrUsersExpr 从 __INITIAL_STATE__ 深度遍历用户形状对象,最多 40 条。
// 字段优先级与 TS user-search.ts 的 readSearchStateViaBrowser 一字不差。
const ssrUsersExpr = `(() => {
  const un = (v) => (v && typeof v === "object" && "_rawValue" in v) ? v._rawValue : v;
  const str = (v) => {
    v = un(v);
    return typeof v === "string" ? v : (v && typeof v === "object" ? String(un(v.url ?? v.urlDefault ?? "")) : "");
  };
  const out = [];
  const seen = new Set();
  const visit = (v, d) => {
    v = un(v);
    if (!v || typeof v !== "object" || d > 10 || seen.has(v)) return;
    seen.add(v);
    const userish = v.red_id != null || v.fans != null || v.xsec_token != null || v.note_count != null || v.sub_title != null;
    const id = String(un(v.user_id ?? v.userId ?? v.userid ?? (userish ? v.id : "") ?? ""));
    const name = String(un(v.nickname ?? v.name ?? ""));
    if (id && name && !v.note_id && !v.noteId) {
      out.push({
        userId: id,
        nickname: name,
        avatar: str(v.image ?? v.avatar ?? v.imageb),
        redId: String(un(v.red_id ?? v.redId ?? "")),
        fans: Number(un(v.fans ?? v.follower_count ?? v.fans_count)) || 0,
      });
    }
    if (Array.isArray(v)) { for (const x of v) visit(x, d + 1); return; }
    for (const k of Object.keys(v)) visit(v[k], d + 1);
  };
  visit(window.__INITIAL_STATE__ || {}, 0);
  return JSON.stringify(out.slice(0, 40));
})()`

// ssrUserNotesExpr 从 __INITIAL_STATE__.user.notes 读取用户主页首屏笔记列表(上限 60 条，覆盖置顶与首屏水合追加)。
const ssrUserNotesExpr = `(() => {
  const un = (v) => (v && typeof v === "object" && "_rawValue" in v) ? v._rawValue : v;
  const userState = un(window.__INITIAL_STATE__?.user) || {};
  const rawNotes = un(userState.notes);
  if (!Array.isArray(rawNotes)) return "[]";
  const flat = [];
  for (const entry of rawNotes) {
    const val = un(entry);
    if (Array.isArray(val)) flat.push(...val);
    else if (val && typeof val === "object") flat.push(val);
  }
  const out = [];
  for (const raw of flat) {
    const item = un(raw);
    if (!item || typeof item !== "object") continue;
    const n = un(item.noteCard ?? item.note_card) || item;
    const noteId = String(un(n.noteId ?? n.note_id ?? n.id ?? item.id ?? "") || "");
    if (!noteId) continue;
    const cover = un(n.cover) || {};
    const user = un(n.user) || {};
    const interact = un(n.interactInfo ?? n.interact_info) || {};
    out.push({
      noteId,
      displayTitle: String(un(n.displayTitle ?? n.display_title ?? n.title ?? "") || ""),
      type: String(un(n.type ?? "") || ""),
      xsecToken: String(un(n.xsecToken ?? n.xsec_token ?? item.xsecToken ?? "") || ""),
      coverUrl: String(un(cover.urlDefault ?? cover.url_default ?? cover.urlPre ?? cover.url_pre ?? cover.url ?? "") || ""),
      width: Number(un(cover.width)) || 0,
      height: Number(un(cover.height)) || 0,
      likedCount: un(interact.likedCount ?? interact.liked_count) ?? 0,
      userId: String(un(user.userId ?? user.user_id ?? "") || ""),
      nickname: String(un(user.nickname ?? user.name ?? "") || ""),
      avatar: String(un(user.avatar ?? user.image ?? "") || ""),
    });
    if (out.length >= 1000) break;
  }
  return JSON.stringify(out);
})()`

// pageLocationExpr 读取当前文档 origin、pathname 与最大可滚动高度。
const pageLocationExpr = `(() => {
  let h = Math.max(document.documentElement?.scrollHeight || 0, document.body?.scrollHeight || 0);
  for (const el of document.querySelectorAll('main, [class*="scroll"], [class*="feed"], [class*="container"]')) {
    if (el.scrollHeight > el.clientHeight + 40 && el.clientHeight > 200) {
      h = Math.max(h, el.scrollHeight);
    }
  }
  return JSON.stringify({
    origin: location.origin,
    pathname: location.pathname,
    scrollHeight: h,
  });
})()`

// scrollStepExpr 分三步向下滚动到底部并触发懒加载,返回滚动后的最大 scrollHeight。
const scrollStepExpr = `(async () => {
  const maxH = () => {
    let h = Math.max(document.documentElement?.scrollHeight || 0, document.body?.scrollHeight || 0);
    for (const el of document.querySelectorAll('main, [class*="scroll"], [class*="feed"], [class*="container"]')) {
      if (el.scrollHeight > el.clientHeight + 40 && el.clientHeight > 200) {
        h = Math.max(h, el.scrollHeight);
      }
    }
    return h;
  };
  const stepTo = (ratio) => {
    const docH = Math.max(document.documentElement?.scrollHeight || 0, document.body?.scrollHeight || 0);
    const targetY = Math.max(0, docH - window.innerHeight);
    window.scrollTo(0, window.scrollY + (targetY - window.scrollY) * ratio);
    for (const el of document.querySelectorAll('main, [class*="scroll"], [class*="feed"], [class*="container"]')) {
      if (el.scrollHeight > el.clientHeight + 40 && el.clientHeight > 200) {
        const maxTop = el.scrollHeight - el.clientHeight;
        el.scrollTop = el.scrollTop + (maxTop - el.scrollTop) * ratio;
      }
    }
  };
  for (let i = 1; i <= 3; i++) {
    stepTo(i / 3);
    await new Promise((r) => setTimeout(r, 300 + Math.floor(Math.random() * 150)));
  }
  return maxH();
})()`

// ssrNoteDetailExpr 从 __INITIAL_STATE__.note.noteDetailMap 读取当前打开笔记的详情(含全文与全量图集)。
const ssrNoteDetailExpr = `(() => {
  const un = (v) => (v && typeof v === "object" && "_rawValue" in v) ? v._rawValue : v;
  const noteState = un(window.__INITIAL_STATE__?.note) || {};
  const rawMap = un(noteState.noteDetailMap);
  if (!rawMap || typeof rawMap !== "object") return "null";
  const pathId = (location.pathname.split("/").pop() || "").trim();
  const entry = un(rawMap[pathId] ?? Object.values(rawMap)[0]);
  const note = un(entry?.note ?? entry?.noteCard ?? entry);
  if (!note || typeof note !== "object") return "null";
  const noteId = String(un(note.noteId ?? note.note_id ?? pathId) || "");
  if (!noteId) return "null";
  const pickStreamUrl = (st) => {
    const s = un(st) || {};
    for (const codec of ["h264", "h265"]) {
      const list = un(s[codec]);
      if (!Array.isArray(list)) continue;
      for (const item of list) {
        const entry = un(item) || {};
        const master = String(un(entry.masterUrl ?? entry.master_url) || "");
        if (master) return master;
        const backups = un(entry.backupUrls ?? entry.backup_urls);
        if (Array.isArray(backups)) {
          for (const b of backups) {
            const bu = String(un(b) || "");
            if (bu) return bu;
          }
        }
      }
    }
    return "";
  };
  const imgsRaw = un(note.imageList ?? note.image_list);
  const images = [];
  if (Array.isArray(imgsRaw)) {
    for (const img of imgsRaw) {
      const o = un(img) || {};
      const url = String(un(o.urlDefault ?? o.url_default ?? o.urlPre ?? o.url_pre ?? o.url) || "");
      if (!url) continue;
      images.push({
        url,
        width: Number(un(o.width)) || 0,
        height: Number(un(o.height)) || 0,
        liveVideo: pickStreamUrl(o.stream),
      });
    }
  }
  const videoUrl = pickStreamUrl(note.video?.media?.stream);
  const user = un(note.user) || {};
  const interact = un(note.interactInfo ?? note.interact_info) || {};
  return JSON.stringify({
    noteId,
    title: String(un(note.title ?? note.displayTitle ?? note.display_title) || ""),
    desc: String(un(note.desc) || ""),
    type: String(un(note.type) || ""),
    time: Number(un(note.time)) || 0,
    images,
    videoUrl,
    likedCount: un(interact.likedCount ?? interact.liked_count) ?? 0,
    commentCount: un(interact.commentCount ?? interact.comment_count) ?? 0,
    shareCount: un(interact.shareCount ?? interact.share_count) ?? 0,
    userId: String(un(user.userId ?? user.user_id) || ""),
    nickname: String(un(user.nickname ?? user.name) || ""),
    avatar: String(un(user.avatar ?? user.image) || ""),
  });
})()`
