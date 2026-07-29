"use client";

import { useState } from "react";
import { ChevronRight, QrCode, ScanLine } from "lucide-react";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@multica/ui/components/ui/dialog";
import teacherZhanQrAsset from "../assets/zhan-laoshi-wechat-qr.png";
import { useT } from "../i18n";

const teacherZhanQrSrc =
  typeof teacherZhanQrAsset === "string"
    ? teacherZhanQrAsset
    : teacherZhanQrAsset.src;

/**
 * Persistent contact entry pinned above the sidebar help launcher.
 * The QR code opens in a focused dialog so it remains large enough to scan.
 */
export function ZhanLaoshiWechatCard() {
  const { t } = useT("layout");
  const [open, setOpen] = useState(false);

  return (
    <>
      <button
        type="button"
        aria-haspopup="dialog"
        onClick={() => setOpen(true)}
        className="group flex w-full items-center gap-2.5 rounded-lg border border-sidebar-border bg-sidebar-accent/45 p-2.5 text-left transition-all hover:border-[#07c160]/30 hover:bg-sidebar-accent hover:shadow-sm focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-[#07c160]/35"
      >
        <span className="flex size-8 shrink-0 items-center justify-center rounded-md bg-[#07c160]/10 text-[#07a94f] ring-1 ring-[#07c160]/15 transition-transform group-hover:scale-[1.03]">
          <QrCode className="size-4" />
        </span>
        <span className="min-w-0 flex-1">
          <span className="block text-xs font-medium text-sidebar-foreground">
            {t(($) => $.sidebar.zhan_wechat_card.title)}
          </span>
          <span className="mt-0.5 block text-[11px] leading-snug text-muted-foreground">
            {t(($) => $.sidebar.zhan_wechat_card.description)}
          </span>
        </span>
        <ChevronRight className="size-3.5 shrink-0 text-muted-foreground/65 transition-transform group-hover:translate-x-0.5 group-hover:text-[#07a94f]" />
      </button>

      <Dialog open={open} onOpenChange={setOpen}>
        <DialogContent className="overflow-hidden p-0 sm:max-w-[380px]">
          <DialogHeader className="border-b border-surface-border bg-surface-hover/45 px-5 py-4 pr-12">
            <DialogTitle>
              {t(($) => $.sidebar.zhan_wechat_card.dialog_title)}
            </DialogTitle>
            <DialogDescription>
              {t(($) => $.sidebar.zhan_wechat_card.dialog_description)}
            </DialogDescription>
          </DialogHeader>

          <div className="px-5 pt-5 pb-6">
            <div className="mx-auto max-w-[310px] rounded-2xl bg-white p-3 shadow-[0_18px_45px_-28px_rgba(0,0,0,0.45)] ring-1 ring-black/8">
              <img
                src={teacherZhanQrSrc}
                alt={t(($) => $.sidebar.zhan_wechat_card.qr_alt)}
                className="aspect-square w-full select-none rounded-xl object-contain"
                draggable={false}
              />
            </div>
            <div className="mt-4 flex items-center justify-center gap-2 text-xs font-medium text-foreground">
              <span className="flex size-6 items-center justify-center rounded-full bg-[#07c160]/10 text-[#07a94f]">
                <ScanLine className="size-3.5" />
              </span>
              {t(($) => $.sidebar.zhan_wechat_card.scan_hint)}
            </div>
          </div>
        </DialogContent>
      </Dialog>
    </>
  );
}
