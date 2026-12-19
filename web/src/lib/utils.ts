import { type ClassValue, clsx } from "clsx";
import { twMerge } from "tailwind-merge";

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs));
}

// copyText 把文本写入剪贴板,返回是否成功。
// 背景:navigator.clipboard 仅在安全上下文(HTTPS / localhost)可用;通过 IP + HTTP
// 访问时它为 undefined,此时降级到 execCommand("copy")。
export async function copyText(text: string): Promise<boolean> {
  if (navigator.clipboard && window.isSecureContext) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      // 继续走降级方案
    }
  }
  let textarea: HTMLTextAreaElement | null = null;
  const active = document.activeElement as HTMLElement | null;
  const previousFocus =
    active && active !== document.body && typeof active.focus === "function" ? active : null;
  try {
    textarea = document.createElement("textarea");
    textarea.value = text;
    textarea.style.position = "fixed";
    textarea.style.left = "-9999px";
    textarea.style.top = "0";
    document.body.appendChild(textarea);
    textarea.focus();
    textarea.select();
    return document.execCommand("copy");
  } catch {
    return false;
  } finally {
    textarea?.remove();
    if (previousFocus && previousFocus.isConnected !== false) {
      try {
        previousFocus.focus({ preventScroll: true });
      } catch {
        // 忽略焦点恢复失败，不影响复制结果
      }
    }
  }
}

type GraphemeSegmenter = {
  segment(input: string): Iterable<{ segment: string }>;
};

const GraphemeSegmenterCtor = (
  Intl as unknown as {
    Segmenter?: new (
      locales?: string | string[],
      options?: { granularity?: "grapheme" },
    ) => GraphemeSegmenter;
  }
).Segmenter;

let graphemeSegmenter: GraphemeSegmenter | null = null;
if (GraphemeSegmenterCtor) {
  try {
    graphemeSegmenter = new GraphemeSegmenterCtor(undefined, { granularity: "grapheme" });
  } catch {
    graphemeSegmenter = null;
  }
}

function firstGrapheme(word: string): string {
  const normalized = word.normalize("NFC");
  if (graphemeSegmenter) {
    for (const part of graphemeSegmenter.segment(normalized)) {
      if (part.segment) return part.segment;
    }
  }
  return Array.from(normalized)[0] ?? "";
}

export const getInitials = (str: string): string => {
  if (typeof str !== "string" || !str.trim()) return "?";

  return (
    str
      .trim()
      .split(/\s+/)
      .filter(Boolean)
      .map(firstGrapheme)
      .join("")
      .toUpperCase() || "?"
  );
};

export function formatCurrency(
  amount: number,
  opts?: {
    currency?: string;
    locale?: string;
    minimumFractionDigits?: number;
    maximumFractionDigits?: number;
    noDecimals?: boolean;
  },
) {
  const { currency = "USD", locale = "en-US", minimumFractionDigits, maximumFractionDigits, noDecimals } = opts ?? {};

  const formatOptions: Intl.NumberFormatOptions = {
    style: "currency",
    currency,
    minimumFractionDigits: noDecimals ? 0 : minimumFractionDigits,
    maximumFractionDigits: noDecimals ? 0 : maximumFractionDigits,
  };

  return new Intl.NumberFormat(locale, formatOptions).format(amount);
}
