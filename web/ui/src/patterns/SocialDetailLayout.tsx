/** 社媒详情弹窗统一定宽定高外壳：左栏媒体占主区，右栏收紧为固定头尾 + 独立滚动正文列。 */

import type { ReactElement, ReactNode } from "react";
import { Dialog, DialogContent, DialogTitle } from "../components/ui/dialog";

interface SocialDetailLayoutProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  accessibleTitle: string;
  hasMedia: boolean;
  media?: ReactNode;
  header: ReactNode;
  body: ReactNode;
  footer?: ReactNode;
}

export function SocialDetailLayout({
  open,
  onOpenChange,
  accessibleTitle,
  hasMedia,
  media,
  header,
  body,
  footer,
}: SocialDetailLayoutProps): ReactElement {
  const dialogSizeClass = hasMedia
    ? "w-[min(1120px,94vw)] h-[min(86vh,760px)] max-w-none sm:max-w-none"
    : "w-[min(640px,92vw)] max-h-[80vh] max-w-none sm:max-w-none";

  const bodyGridClass = hasMedia
    ? "grid h-full min-h-0 grid-cols-1 grid-rows-[minmax(0,1fr)_minmax(190px,38%)] md:grid-cols-[minmax(0,1fr)_320px] lg:grid-cols-[minmax(0,1fr)_350px] md:grid-rows-1"
    : "flex max-h-[80vh] min-h-0 flex-col";

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        className={`${dialogSizeClass} gap-0 overflow-hidden rounded-2xl border-border/80 bg-background p-0`}
      >
        <DialogTitle className="sr-only">{accessibleTitle}</DialogTitle>
        <div className={bodyGridClass}>
          {hasMedia && <div className="min-h-0 overflow-hidden">{media}</div>}

          <aside
            className={
              "flex min-h-0 flex-col overflow-hidden bg-background " +
              (hasMedia ? "h-full border-t border-border/60 md:border-t-0 md:border-l" : "")
            }
          >
            <div className="shrink-0 border-b border-border/60 px-4 py-3 pr-11">{header}</div>

            <div className="ui-scrollbar min-h-0 flex-1 overflow-y-auto px-4 py-3.5">{body}</div>

            {footer !== undefined && (
              <div className="shrink-0 border-t border-border/60 px-4 py-2.5">{footer}</div>
            )}
          </aside>
        </div>
      </DialogContent>
    </Dialog>
  );
}
