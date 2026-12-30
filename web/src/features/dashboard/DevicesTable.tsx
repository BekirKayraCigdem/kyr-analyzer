import { useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import {
  createColumnHelper,
  createPaginatedRowModel,
  createSortedRowModel,
  rowPaginationFeature,
  rowSelectionFeature,
  rowSortingFeature,
  sortFn_basic,
  sortFn_text,
  tableFeatures,
  useTable,
} from "@tanstack/react-table";
import { ArrowDown, ArrowUp, ArrowUpDown, ChevronLeft, ChevronRight, MoreHorizontal, Router, Search, SearchX } from "lucide-react";
import { Link } from "react-router";
import type { Device, TopRow } from "../../api/types";
import { useMe } from "../../app/useMe";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import { Badge } from "../../components/ui/badge";
import { Button, buttonVariants } from "../../components/ui/button";
import { Card, CardHeader, CardTitle } from "../../components/ui/card";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from "../../components/ui/dropdown-menu";
import { Segmented } from "../../components/ui/segmented";
import { Skeleton } from "../../components/ui/skeleton";
import { EmptyState, ErrorState } from "../../components/ui/states";
import { useT, type TKey } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { cn } from "../../lib/cn";
import { filterToSearch } from "../../lib/filter";
import { formatAgo, formatCount, formatDateTime } from "../../lib/format";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { useNow } from "../../lib/useNow";
import { useDevices } from "../devices/useDevices";
import { BlockDialog, type BlockOrigin, type BlockRequest } from "./BlockDialog";
import { DeviceDrawer } from "./DeviceDrawer";
import { deviceName, statusOf, type DevStatus } from "./deviceStatus";

type Line = {
  id: string;
  device: Device;
  status: DevStatus;
  rank: number;
  name: string;
  devid: string;
  ip: string;
  transport: string;
  last: number;
  logs: number; // -1: aralıkta veri yok
};

const features = tableFeatures({
  rowSortingFeature,
  sortedRowModel: createSortedRowModel(),
  sortFns: { text: sortFn_text, basic: sortFn_basic },
  rowPaginationFeature,
  paginatedRowModel: createPaginatedRowModel(),
  rowSelectionFeature,
});
const helper = createColumnHelper<typeof features, Line>();
const columns = helper.columns([
  helper.accessor("rank", { id: "status", sortFn: "basic" }),
  helper.accessor("name", { id: "name", sortFn: "text" }),
  helper.accessor("devid", { id: "devid", sortFn: "text" }),
  helper.accessor("ip", { id: "ip", sortFn: "text" }),
  helper.accessor("transport", { id: "transport", sortFn: "text" }),
  helper.accessor("last", { id: "last", sortFn: "basic", sortDescFirst: true }),
  helper.accessor("logs", { id: "logs", sortFn: "basic", sortDescFirst: true }),
]);

const NO_DEVICES: Device[] = [];
const NO_TOP: TopRow[] = [];
const RANK: Record<DevStatus, number> = { online: 0, silent: 1, blocked: 2 };
const STATUS_KEY: Record<DevStatus, TKey> = { online: "dash.dev.online", silent: "dash.dev.silent", blocked: "dash.dev.blocked" };
const STATUS_VARIANT = { online: "success", silent: "warning", blocked: "danger" } as const;
const PAGE_SIZES = [10, 25, 50];
// Dar ekranda gizlenen düşük öncelikli sütunlar.
const LOW = "hidden min-[900px]:table-cell";

// Küçük satır içi uyarı: "yenilenemedi · Yeniden dene".
function InlineRetry({ text, onRetry }: { text: string; onRetry: () => void }) {
  const { t } = useT();
  return (
    <p role="status" className="m-0 flex flex-wrap items-center gap-2 px-4 pb-2 text-xs text-muted">
      <span>{text}</span>
      <Button variant="ghost" size="sm" className="h-6 px-2" onClick={onRetry}>
        {t("common.retryShort")}
      </Button>
    </p>
  );
}

type StatusFilter = "all" | DevStatus;

export function DevicesTable() {
  const { t, lang } = useT();
  const { isAdmin } = useMe();
  const { filter } = useGlobalFilter();
  const now = useNow(30_000);
  const devs = useDevices();
  // Cihaz başına sayı küresel cihaz filtresinden bağımsızdır (aksi halde filtre dışı cihazlar 0 görünür).
  const top = useOverviewQuery<TopRow[]>("/api/stats/top", { dim: "devid", metric: "logs", limit: "1000" }, { ignoreDevices: true });
  const devices = devs.data?.data ?? NO_DEVICES;
  const topRows = top.data?.data ?? NO_TOP;

  const [search, setSearch] = useState("");
  const [status, setStatus] = useState<StatusFilter>("all");
  const [openId, setOpenId] = useState<string | null>(null);
  const [menuFor, setMenuFor] = useState<string | null>(null);
  const [block, setBlock] = useState<BlockRequest | null>(null);
  const [focusId, setFocusId] = useState<string | null>(null);
  const rowEls = useRef(new Map<string, HTMLTableRowElement>());
  const searchEl = useRef<HTMLInputElement>(null);
  const lastOpened = useRef<string | null>(null); // çekmece kapanınca odak bu satıra döner

  const logsBy = useMemo(() => new Map(topRows.map((r) => [r.key, r.logs])), [topRows]);
  const all = useMemo<Line[]>(
    () =>
      devices.map((d) => {
        const s = statusOf(d, now);
        return {
          id: d.devid,
          device: d,
          status: s,
          rank: RANK[s],
          name: deviceName(d),
          devid: d.devid,
          ip: d.source_ip,
          transport: d.transport,
          last: d.last_seen,
          logs: top.data ? (logsBy.get(d.devid) ?? 0) : -1,
        };
      }),
    [devices, now, logsBy, top.data],
  );
  const lines = useMemo(() => {
    const q = search.trim().toLowerCase();
    return all.filter(
      (l) =>
        (status === "all" || l.status === status) &&
        (q === "" || l.name.toLowerCase().includes(q) || l.devid.toLowerCase().includes(q) || l.ip.toLowerCase().includes(q)),
    );
  }, [all, search, status]);

  const table = useTable({
    features,
    columns,
    data: lines,
    getRowId: (l) => l.id,
    enableRowSelection: isAdmin,
    initialState: { pagination: { pageIndex: 0, pageSize: 10 } },
  });
  const rows = table.getRowModel().rows;
  const pageCount = Math.max(1, table.getPageCount());
  const pageIndex = table.state.pagination.pageIndex;
  const pageSize = table.state.pagination.pageSize;
  const selected = table.getSelectedRowModel().rows.map((r) => r.original.device);
  const toBlock = selected.filter((d) => d.status !== "blocked");
  const toUnblock = selected.filter((d) => d.status === "blocked");
  // Odaktaki satır sıralama/sayfalama/süzme ile sayfadan çıktıysa tek Tab durağı ilk satıra geçer.
  const focusOnPage = focusId !== null && rows.some((x) => x.id === focusId);
  const openDevice = openId ? devices.find((d) => d.devid === openId) : undefined;
  const filtered = search.trim() !== "" || status !== "all";

  const logsSearch = (devid: string) => {
    const p = filterToSearch(filter);
    p.delete("devid");
    p.append("devid", devid);
    return `/logs?${p.toString()}`;
  };

  const focusRow = (id: string | undefined) => {
    if (!id) return;
    setFocusId(id);
    rowEls.current.get(id)?.focus();
  };
  const onRowKey = (e: KeyboardEvent<HTMLTableRowElement>, id: string, index: number) => {
    if (e.target !== e.currentTarget) return; // iç denetimler kendi tuşlarını yönetir
    switch (e.key) {
      case "ArrowDown":
        e.preventDefault();
        focusRow(rows[Math.min(index + 1, rows.length - 1)]?.id);
        break;
      case "ArrowUp":
        e.preventDefault();
        focusRow(rows[Math.max(index - 1, 0)]?.id);
        break;
      case "Home":
        e.preventDefault();
        focusRow(rows[0]?.id);
        break;
      case "End":
        e.preventDefault();
        focusRow(rows[rows.length - 1]?.id);
        break;
      case "Enter":
        e.preventDefault();
        lastOpened.current = id;
        setOpenId(id);
        break;
      case "ContextMenu":
        e.preventDefault();
        setMenuFor(id);
        break;
      case "F10":
        if (e.shiftKey) {
          e.preventDefault();
          setMenuFor(id);
        }
        break;
    }
  };

  // Onay penceresi kapanınca odağı tetikleyiciye döndürür (menü öğesi / seçim çubuğu kaldırılmış olabilir).
  const returnFocus = (req: BlockRequest) => {
    const o: BlockOrigin = req.origin;
    if (o.kind === "row") rowEls.current.get(o.id)?.focus();
    else if (o.kind === "drawer") document.querySelector<HTMLElement>("[data-drawer-block]")?.focus();
    else searchEl.current?.focus();
  };

  const clear = () => {
    setSearch("");
    setStatus("all");
  };

  const sortHeader = (id: string, label: string, extra?: string, align?: "right") => {
    const col = table.getColumn(id)!;
    const dir = col.getIsSorted();
    const Icon = dir === "asc" ? ArrowUp : dir === "desc" ? ArrowDown : ArrowUpDown;
    return (
      <th
        scope="col"
        aria-sort={dir === "asc" ? "ascending" : dir === "desc" ? "descending" : "none"}
        className={cn("border-b border-border px-3 py-2 text-xs font-medium text-muted", align === "right" ? "text-right" : "text-left", extra)}
      >
        <button
          type="button"
          aria-label={t("dash.dev.sortBy", { col: label })}
          onClick={col.getToggleSortingHandler()}
          className="inline-flex items-center gap-1 rounded border-0 bg-transparent p-0 text-xs font-medium text-inherit shadow-none hover:bg-transparent hover:text-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
        >
          {label}
          <Icon size={12} aria-hidden="true" className={dir ? "text-fg" : "opacity-50"} />
        </button>
      </th>
    );
  };

  let body: ReactNode;
  if (devs.error && !devs.data) {
    body = <ErrorState message={`${t("dash.dev.error")}: ${translateServerMessage(devs.error.message, lang)}`} onRetry={() => void devs.refetch()} />;
  } else if (devs.isLoading) {
    body = (
      <div role="status" className="grid gap-2 p-4">
        <span className="sr-only">{t("common.loading")}</span>
        {Array.from({ length: 5 }, (_, i) => (
          <Skeleton key={i} className="h-9 w-full" />
        ))}
      </div>
    );
  } else if (devices.length === 0) {
    body = (
      <EmptyState
        icon={<Router size={24} />}
        title={t("dash.dev.empty")}
        body={t("dash.dev.emptyBody")}
        action={
          isAdmin ? (
            <Link to="/devices" className={buttonVariants({ variant: "outline", size: "sm" })}>
              {t("devices.add")}
            </Link>
          ) : undefined
        }
      />
    );
  } else {
    body = (
      <>
        <div className="flex flex-wrap items-center gap-2 px-4 pb-3">
          <label className="relative block min-w-0 flex-1 basis-56">
            <span className="sr-only">{t("dash.dev.search")}</span>
            <Search size={14} aria-hidden="true" className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-muted" />
            <input
              ref={searchEl}
              type="search"
              value={search}
              onChange={(e) => setSearch(e.target.value)}
              placeholder={t("dash.dev.searchPh")}
              className="h-8 w-full rounded-control border border-border bg-bg py-0 pl-8 pr-3 text-sm text-fg shadow-none placeholder:text-muted"
            />
          </label>
          <Segmented
            label={t("dash.dev.statusFilter")}
            value={status}
            onChange={setStatus}
            options={[
              { value: "all", label: t("dash.dev.all") },
              { value: "online", label: t("dash.dev.online") },
              { value: "silent", label: t("dash.dev.silent") },
              { value: "blocked", label: t("dash.dev.blocked") },
            ]}
          />
          {isAdmin && selected.length > 0 && (
            <div className="flex items-center gap-2" role="group" aria-label={t("dash.dev.selected", { n: selected.length })}>
              <span className="num text-xs text-muted">{t("dash.dev.selected", { n: selected.length })}</span>
              <Button variant="outline" size="sm" disabled={toBlock.length === 0} onClick={() => setBlock({ devices: toBlock, action: "block", origin: { kind: "bulk" } })}>
                {t("devices.block")}
              </Button>
              <Button variant="outline" size="sm" disabled={toUnblock.length === 0} onClick={() => setBlock({ devices: toUnblock, action: "unblock", origin: { kind: "bulk" } })}>
                {t("devices.unblock")}
              </Button>
            </div>
          )}
        </div>
        <p role="status" className="sr-only">
          {t("dash.dev.count", { n: lines.length })}
        </p>
        {devs.isError && <InlineRetry text={t("dash.dev.stale")} onRetry={() => void devs.refetch()} />}
        {top.isError && <InlineRetry text={t("dash.dev.topError")} onRetry={() => void top.refetch()} />}
        {lines.length === 0 ? (
          <EmptyState
            icon={<SearchX size={24} />}
            title={t("dash.dev.noResults")}
            body={t("dash.dev.noResultsBody")}
            action={
              filtered ? (
                <Button variant="outline" size="sm" onClick={clear}>
                  {t("dash.dev.clear")}
                </Button>
              ) : undefined
            }
          />
        ) : (
          <>
            <div className="overflow-x-auto">
              <table className="w-full border-collapse text-sm" data-testid="devices-table">
                <thead>
                  <tr>
                    {isAdmin && (
                      <th scope="col" className="w-10 border-b border-border px-3 py-2">
                        <input
                          type="checkbox"
                          aria-label={t("dash.dev.selectAll")}
                          checked={table.getIsAllPageRowsSelected()}
                          ref={(el) => {
                            if (el) el.indeterminate = table.getIsSomePageRowsSelected() && !table.getIsAllPageRowsSelected();
                          }}
                          onChange={table.getToggleAllPageRowsSelectedHandler()}
                          className="m-0 h-4 w-4 p-0"
                        />
                      </th>
                    )}
                    {sortHeader("status", t("common.status"))}
                    {sortHeader("name", t("common.name"))}
                    {sortHeader("devid", t("dash.dev.colDevid"), LOW)}
                    {sortHeader("ip", t("devices.colSourceIp"), LOW)}
                    {sortHeader("transport", t("devices.colTransport"), LOW)}
                    {sortHeader("last", t("dash.dev.colLast"))}
                    {sortHeader("logs", t("dash.dev.colLogs"), LOW, "right")}
                    <th scope="col" className="w-10 border-b border-border px-3 py-2">
                      <span className="sr-only">{t("dash.dev.open")}</span>
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {rows.map((row, index) => {
                    const l = row.original;
                    const d = l.device;
                    const tabbable = focusOnPage ? focusId === row.id : index === 0;
                    return (
                      <tr
                        key={row.id}
                        ref={(el) => {
                          if (el) rowEls.current.set(row.id, el);
                          else rowEls.current.delete(row.id);
                        }}
                        tabIndex={tabbable ? 0 : -1}
                        data-state={row.getIsSelected() ? "selected" : undefined}
                        onFocus={(e) => e.target === e.currentTarget && setFocusId(row.id)}
                        onClick={() => {
                          lastOpened.current = row.id;
                          setOpenId(row.id);
                        }}
                        onKeyDown={(e) => onRowKey(e, row.id, index)}
                        className="cursor-pointer transition-colors duration-150 ease-out hover:bg-surface-2 focus-visible:bg-surface-2 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent data-[state=selected]:bg-accent-soft"
                      >
                        {isAdmin && (
                          <td className="border-b border-border px-3 py-2" onClick={(e) => e.stopPropagation()} onKeyDown={(e) => e.stopPropagation()}>
                            <input
                              type="checkbox"
                              aria-label={t("dash.dev.selectRow", { name: l.name })}
                              checked={row.getIsSelected()}
                              onChange={row.getToggleSelectedHandler()}
                              className="m-0 h-4 w-4 p-0"
                            />
                          </td>
                        )}
                        <td className="border-b border-border px-3 py-2">
                          <Badge variant={STATUS_VARIANT[l.status]}>{t(STATUS_KEY[l.status])}</Badge>
                        </td>
                        <td className="max-w-[16rem] truncate border-b border-border px-3 py-2 font-medium">{l.name}</td>
                        <td className={cn("mono border-b border-border px-3 py-2 text-xs", LOW)}>{l.devid}</td>
                        <td className={cn("mono border-b border-border px-3 py-2 text-xs", LOW)}>{l.ip}</td>
                        <td className={cn("mono border-b border-border px-3 py-2 text-xs uppercase", LOW)}>{l.transport}</td>
                        <td className="num whitespace-nowrap border-b border-border px-3 py-2 text-muted" title={l.last > 0 ? formatDateTime(l.last) : undefined}>
                          {formatAgo(l.last, now)}
                        </td>
                        <td className={cn("num border-b border-border px-3 py-2 text-right", LOW)}>{l.logs < 0 ? "–" : formatCount(l.logs)}</td>
                        <td className="border-b border-border px-2 py-1 text-right" onClick={(e) => e.stopPropagation()} onKeyDown={(e) => e.stopPropagation()}>
                          <DropdownMenu open={menuFor === row.id} onOpenChange={(o) => setMenuFor(o ? row.id : null)}>
                            <DropdownMenuTrigger asChild>
                              <Button variant="ghost" size="icon" className="h-8 w-8" aria-label={t("dash.dev.actions", { name: l.name })}>
                                <MoreHorizontal size={16} aria-hidden="true" />
                              </Button>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent align="end">
                              <DropdownMenuItem
                                onSelect={() => {
                                  lastOpened.current = row.id;
                                  setOpenId(row.id);
                                }}
                              >{t("dash.dev.open")}</DropdownMenuItem>
                              <DropdownMenuItem asChild>
                                <Link to={logsSearch(d.devid)} className="text-fg no-underline">
                                  {t("dash.dev.showLogs")}
                                </Link>
                              </DropdownMenuItem>
                              {isAdmin && (
                                <>
                                  <DropdownMenuSeparator />
                                  <DropdownMenuItem
                                    className={d.status === "blocked" ? undefined : "text-danger"}
                                    onSelect={() => setBlock({ devices: [d], action: d.status === "blocked" ? "unblock" : "block", origin: { kind: "row", id: row.id } })}
                                  >
                                    {d.status === "blocked" ? t("devices.unblock") : t("devices.block")}
                                  </DropdownMenuItem>
                                </>
                              )}
                            </DropdownMenuContent>
                          </DropdownMenu>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
            <div className="flex flex-wrap items-center justify-between gap-2 px-4 py-3 text-xs text-muted">
              <label className="flex items-center gap-2">
                {t("dash.dev.rowsPerPage")}
                <select
                  value={pageSize}
                  onChange={(e) => table.setPageSize(Number(e.target.value))}
                  className="num h-8 rounded-control border border-border bg-bg px-2 py-0 text-xs text-fg shadow-none"
                >
                  {PAGE_SIZES.map((n) => (
                    <option key={n} value={n}>
                      {n}
                    </option>
                  ))}
                </select>
              </label>
              <div className="flex items-center gap-2">
                <span className="num">{t("dash.dev.page", { n: pageIndex + 1, total: pageCount })}</span>
                <Button variant="outline" size="icon" className="h-8 w-8" aria-label={t("dash.dev.prev")} disabled={!table.getCanPreviousPage()} onClick={() => table.previousPage()}>
                  <ChevronLeft size={14} aria-hidden="true" />
                </Button>
                <Button variant="outline" size="icon" className="h-8 w-8" aria-label={t("dash.dev.next")} disabled={!table.getCanNextPage()} onClick={() => table.nextPage()}>
                  <ChevronRight size={14} aria-hidden="true" />
                </Button>
              </div>
            </div>
          </>
        )}
      </>
    );
  }

  return (
    <Card data-testid="devices" className="min-w-0 overflow-hidden">
      <CardHeader className="pb-3">
        <CardTitle>{t("dash.dev.title")}</CardTitle>
        {devices.length > 0 && <span className="num text-xs text-muted">{devices.length}</span>}
      </CardHeader>
      {body}
      <DeviceDrawer
        device={openDevice}
        now={now}
        onClose={() => setOpenId(null)}
        onRestoreFocus={() => rowEls.current.get(lastOpened.current ?? "")?.focus()}
        onBlock={isAdmin ? (d) => setBlock({ devices: [d], action: d.status === "blocked" ? "unblock" : "block", origin: { kind: "drawer" } }) : undefined}
        logsHref={logsSearch}
      />
      <BlockDialog
        request={block}
        onCancel={() => setBlock(null)}
        onConfirm={() => {
          setBlock(null);
          table.resetRowSelection(true);
        }}
        returnFocus={returnFocus}
      />
    </Card>
  );
}
