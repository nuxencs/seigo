import { ChevronLeft, ChevronRight, ChevronsLeft, ChevronsRight } from "lucide-react";
import { useState, type FormEvent } from "react";
import { paginationRangeLabel, type PagePagination } from "../lib/pagination";

export function PaginationBar({ fetching, onPage, page, pagination }: { fetching: boolean; onPage: (page: number) => void; page: number; pagination: PagePagination }) {
  const totalPages = Math.max(1, Math.ceil(pagination.total / pagination.limit));
  return <footer className="pagination-bar"><span>{paginationRangeLabel(pagination)}</span><div className="pagination-controls"><button aria-label="First page" className="icon-button icon-button--compact" disabled={fetching || page <= 1} onClick={() => onPage(1)} title="First page" type="button"><ChevronsLeft aria-hidden="true" /></button><button aria-label="Previous page" className="icon-button icon-button--compact" disabled={fetching || page <= 1} onClick={() => onPage(page - 1)} title="Previous page" type="button"><ChevronLeft aria-hidden="true" /></button><PageJump fetching={fetching} key={`${page}-${totalPages}`} onPage={onPage} page={page} totalPages={totalPages} /><button aria-label="Next page" className="icon-button icon-button--compact" disabled={fetching || page >= totalPages} onClick={() => onPage(page + 1)} title="Next page" type="button"><ChevronRight aria-hidden="true" /></button><button aria-label="Last page" className="icon-button icon-button--compact" disabled={fetching || page >= totalPages} onClick={() => onPage(totalPages)} title="Last page" type="button"><ChevronsRight aria-hidden="true" /></button></div></footer>;
}

function PageJump({ fetching, onPage, page, totalPages }: { fetching: boolean; onPage: (page: number) => void; page: number; totalPages: number }) {
  const [pageInput, setPageInput] = useState(String(page));
  const inputPage = clampPage(Number.parseInt(pageInput, 10) || 1, totalPages);
  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setPageInput(String(inputPage));
    if (inputPage !== page) onPage(inputPage);
  }
  function changeInput(value: string) {
    if (value === "") { setPageInput(""); return; }
    setPageInput(String(clampPage(Number.parseInt(value, 10) || 1, totalPages)));
  }
  return <form className="page-jump" onSubmit={submit}><label><span>Page</span><input aria-label="Page number" inputMode="numeric" max={totalPages} min={1} onBlur={() => setPageInput(String(inputPage))} onChange={(event) => changeInput(event.target.value)} type="number" value={pageInput} /></label><span>of {totalPages}</span><button className="button button--compact" disabled={fetching || pageInput === "" || inputPage === page} type="submit">Go</button></form>;
}

function clampPage(page: number, totalPages: number) { return Math.min(totalPages, Math.max(1, page)); }
