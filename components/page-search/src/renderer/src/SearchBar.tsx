/** 搜索条：磨砂指令条风格，支持 `/` 全局聚焦、清空、搜索/取消；跳过 IME 组合态。 */

import { useEffect, useRef, type ReactElement } from "react";
import {
  Button,
  InputGroup,
  InputGroupAddon,
  InputGroupButton,
  InputGroupInput,
  Kbd,
} from "@demo/ui";
import { Search, X } from "lucide-react";

interface SearchBarProps {
  keyword: string;
  onKeywordChange: (value: string) => void;
  searching: boolean;
  onSearch: () => void;
  onCancel: () => void;
}

export function SearchBar({
  keyword,
  onKeywordChange,
  searching,
  onSearch,
  onCancel,
}: SearchBarProps): ReactElement {
  const inputRef = useRef<HTMLInputElement>(null);
  const canSearch = keyword.trim() !== "" && !searching;
  const hasText = keyword !== "";

  useEffect(() => {
    const onGlobalKey = (e: KeyboardEvent): void => {
      if (e.key !== "/" || e.ctrlKey || e.metaKey || e.altKey) return;
      const target = e.target as HTMLElement | null;
      const tag = target?.tagName ?? "";
      if (tag === "INPUT" || tag === "TEXTAREA" || target?.isContentEditable) {
        return;
      }
      e.preventDefault();
      inputRef.current?.focus();
    };
    window.addEventListener("keydown", onGlobalKey);
    return () => window.removeEventListener("keydown", onGlobalKey);
  }, []);

  return (
    <div className="flex flex-wrap items-center gap-2.5">
      <InputGroup className="h-10 min-w-56 flex-1 rounded-xl border-border/70 bg-background/70 shadow-none">
        <InputGroupAddon align="inline-start">
          <Search className="size-4 text-primary" />
        </InputGroupAddon>
        <InputGroupInput
          ref={inputRef}
          data-testid="search-input"
          placeholder="搜索主播、UP 主、频道或播客（按 / 聚焦）…"
          value={keyword}
          autoFocus
          onChange={(e) => onKeywordChange(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && !e.nativeEvent.isComposing && canSearch) {
              onSearch();
            }
          }}
        />
        <InputGroupAddon align="inline-end" className="gap-1.5">
          {hasText && !searching && (
            <InputGroupButton
              size="icon-xs"
              aria-label="清空关键词"
              onClick={() => onKeywordChange("")}
            >
              <X className="size-3.5" />
            </InputGroupButton>
          )}
          <Kbd className="hidden sm:inline-flex">Enter</Kbd>
        </InputGroupAddon>
      </InputGroup>

      {searching ? (
        <Button
          data-testid="search-cancel"
          variant="outline"
          className="h-10 rounded-xl px-4"
          onClick={onCancel}
        >
          <X className="size-4" />
          取消
        </Button>
      ) : (
        <Button
          data-testid="search-submit"
          className="h-10 rounded-xl px-5 shadow-xs"
          disabled={!canSearch}
          onClick={onSearch}
        >
          <Search className="size-4" />
          搜索
        </Button>
      )}
    </div>
  );
}
