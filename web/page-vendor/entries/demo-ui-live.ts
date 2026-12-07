/**
 * 直播页共享层入口：@demo/ui/live 导出面。
 * 仅 external react 系与 platform-icons；@demo/ui 相对原语按需内联进本 entry，
 * 避免与 demo-ui 形成自引用，同时避免直播页拉取 1 MB 全量组件库。
 */

export * from "@demo/ui/live";
