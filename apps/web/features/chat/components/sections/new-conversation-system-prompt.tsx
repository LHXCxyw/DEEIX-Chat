"use client";

import { ScrollText } from "lucide-react";
import { useTranslations } from "next-intl";
import * as React from "react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Textarea } from "@/components/ui/textarea";
import {
  NEW_CONVERSATION_SYSTEM_PROMPT_MAX_CHARS,
  readNewConversationSystemPrompt,
  writeNewConversationSystemPrompt,
} from "@/shared/lib/new-conversation-system-prompt";
import { cn } from "@/lib/utils";

// 新会话系统提示词：首条消息前还没有会话实体，先把提示词存为草稿，
// 创建会话时随请求提交；创建后仍可在会话标题菜单里修改。
export function NewConversationSystemPrompt({ className }: { className?: string }) {
  const t = useTranslations("chat.newConversationPrompt");
  const common = useTranslations("common.actions");
  const [open, setOpen] = React.useState(false);
  const [value, setValue] = React.useState("");
  const [configured, setConfigured] = React.useState(false);

  React.useEffect(() => {
    setConfigured(Boolean(readNewConversationSystemPrompt()));
  }, []);

  React.useEffect(() => {
    if (open) {
      setValue(readNewConversationSystemPrompt());
    }
  }, [open]);

  const save = () => {
    writeNewConversationSystemPrompt(value);
    const next = Boolean(value.trim());
    setConfigured(next);
    setOpen(false);
    toast.success(next ? t("saved") : t("cleared"));
  };

  return (
    <>
      <button
        type="button"
        className={cn(
          "inline-flex h-7 items-center gap-1.5 rounded-full border border-border/60 bg-background/70 px-2.5 text-[11px] text-muted-foreground backdrop-blur transition-colors hover:border-border hover:bg-background hover:text-foreground",
          className,
        )}
        onClick={() => setOpen(true)}
      >
        <ScrollText className="size-3.5" strokeWidth={1.8} />
        {configured ? t("triggerSet") : t("trigger")}
      </button>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="sm:max-w-xl">
          <DialogHeader>
            <DialogTitle>{t("title")}</DialogTitle>
            <DialogDescription>{t("description")}</DialogDescription>
          </DialogHeader>
          <form
            onSubmit={(event) => {
              event.preventDefault();
              save();
            }}
            className="space-y-3"
          >
            <Textarea
              autoFocus
              value={value}
              onChange={(event) => setValue(event.target.value)}
              placeholder={t("placeholder")}
              maxLength={NEW_CONVERSATION_SYSTEM_PROMPT_MAX_CHARS}
              rows={8}
              className="min-h-48 resize-y"
            />
            <div className="flex justify-end text-xs tabular-nums text-muted-foreground">
              <span>{t("count", { count: value.length })}</span>
            </div>
            <DialogFooter>
              <Button type="button" variant="ghost" onClick={() => setOpen(false)}>
                {common("cancel")}
              </Button>
              <Button type="submit">{common("save")}</Button>
            </DialogFooter>
          </form>
        </DialogContent>
      </Dialog>
    </>
  );
}
