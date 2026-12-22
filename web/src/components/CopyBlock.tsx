import { Copy } from "lucide-react";
import { useT } from "../i18n";
import { Button } from "./ui/button";
import { toast } from "./ui/toaster";

// Kopyalanabilir komut metni. HTTP'de pano kapalıdır; o zaman metin elle seçilir.
export function CopyBlock({ text, label }: { text: string; label: string }) {
  const { t } = useT();
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text);
      toast.success(t("block.copied"));
    } catch {
      toast.error(t("block.copyFail"));
    }
  };
  return (
    <div className="grid min-w-0 gap-2">
      <pre tabIndex={0} aria-label={label} className="mono m-0 overflow-x-auto rounded-control bg-surface-2 p-3 text-xs">{text}</pre>
      <div>
        <Button variant="outline" size="sm" aria-label={`${t("block.copy")}: ${label}`} onClick={() => void copy()}>
          <Copy size={14} aria-hidden="true" />
          {t("block.copy")}
        </Button>
      </div>
    </div>
  );
}
