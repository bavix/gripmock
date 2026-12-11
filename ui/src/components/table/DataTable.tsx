import { useState, useCallback, useEffect, useMemo, Fragment, type ReactNode, type CSSProperties } from 'react';
import {
  useTable, flexRender,
  type SortingState, type SortDirection, type RowData,
} from '@tanstack/react-table';
import { tableFeatures, type Column, type RowOf, type TableOf } from './tableFeatures';
import { ChevronDown, ChevronUp, ChevronsUpDown, ChevronRight } from 'lucide-react';

type Density = 'compact' | 'normal' | 'comfortable';
type Sorted = false | SortDirection;

const DENSITY_STYLES: Record<Density, CSSProperties> = {
  compact: { height: 36, fontSize: 12.5, padding: '0 10px' },
  normal: { height: 40, fontSize: 14, padding: '0 12px' },
  comfortable: { height: 48, fontSize: 14, padding: '0 14px' },
};

interface DataTableProps<T extends RowData> {
  data: T[];
  columns: Column<T>[];
  loading?: boolean;
  error?: string;
  emptyMessage?: string;
  getRowId?: (row: T) => string;
  renderExpanded?: (row: T) => ReactNode;
  /** Server-side pagination: total row count + controlled page state. */
  manualPagination?: boolean;
  rowCount?: number;
  pageIndex?: number;
  pageSize?: number;
  onPageChange?: (pageIndex: number) => void;
}

function ariaSortValue(canSort: boolean, sorted: Sorted): 'ascending' | 'descending' | 'none' | undefined {
  if (!canSort) return undefined;
  if (sorted === 'asc') return 'ascending';
  if (sorted === 'desc') return 'descending';
  return 'none';
}

function SortIcon({ sorted }: Readonly<{ sorted: Sorted }>) {
  if (sorted === 'asc') return <ChevronUp size={12} />;
  if (sorted === 'desc') return <ChevronDown size={12} />;
  return <ChevronsUpDown size={12} style={{ opacity: 0.3 }} />;
}

function ExpandChevron({ expanded }: Readonly<{ expanded: boolean }>) {
  return (
    <button type="button" style={{ border: 'none', background: 'none', cursor: 'pointer', color: 'var(--text-muted)', padding: 0, display: 'flex' }} tabIndex={-1}>
      {expanded ? <ChevronDown size={13} /> : <ChevronRight size={13} />}
    </button>
  );
}

function TableHead<T extends RowData>({ table }: Readonly<{ table: TableOf<T> }>) {
  return (
    <thead>
      {table.getHeaderGroups().map((hg) => (
        <tr key={hg.id}>
          {hg.headers.map((h) => {
            const canSort = h.column.getCanSort();
            const sorted = h.column.getIsSorted();
            return (
              <th key={h.id} onClick={h.column.getToggleSortingHandler()}
                aria-sort={ariaSortValue(canSort, sorted)}
                style={{
                  textAlign: 'left', padding: '10px 12px', fontWeight: 600, fontSize: 12,
                  color: 'var(--text-secondary)',
                  borderBottom: '1px solid var(--border)', cursor: canSort ? 'pointer' : 'default',
                  whiteSpace: 'nowrap', position: 'sticky', top: 0, background: 'var(--bg-secondary)', zIndex: 1, width: h.getSize(),
                }}>
                <span style={{ display: 'flex', alignItems: 'center', gap: 4 }}>
                  {flexRender(h.column.columnDef.header, h.getContext())}
                  {canSort && <SortIcon sorted={sorted} />}
                </span>
              </th>
            );
          })}
        </tr>
      ))}
    </thead>
  );
}

interface RowProps<T extends RowData> {
  row: RowOf<T>;
  density: Density;
  canExpand: boolean;
  expandedId: string | null;
  setExpandedId: (id: string | null) => void;
  renderExpanded?: (row: T) => ReactNode;
  colCount: number;
}

function TableRow<T extends RowData>({ row, density, canExpand, expandedId, setExpandedId, renderExpanded, colCount }: Readonly<RowProps<T>>) {
  const isExpanded = expandedId === row.id;
  const handleRowClick = () => {
    if (canExpand) setExpandedId(isExpanded ? null : row.id);
  };
  return (
    <Fragment>
      <tr className={canExpand ? 'hover-row' : undefined}
        style={{ borderBottom: isExpanded ? 'none' : '1px solid var(--border)', cursor: canExpand ? 'pointer' : undefined, background: isExpanded ? 'var(--bg-secondary)' : undefined }}
        onClick={handleRowClick}>
        {row.getVisibleCells().map((cell) => (
          <td key={cell.id} onClick={cell.column.id === '_sel' ? (e) => e.stopPropagation() : undefined}
            style={{ ...DENSITY_STYLES[density], whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis' }}>
            {flexRender(cell.column.columnDef.cell, cell.getContext())}
          </td>
        ))}
      </tr>
      {isExpanded && renderExpanded && (
        <tr style={{ background: 'var(--bg-secondary)' }}>
          <td colSpan={colCount} style={{ padding: 0, borderBottom: '1px solid var(--border)' }}>
            <div style={{ padding: '10px 10px 10px 38px' }}>
              {renderExpanded(row.original)}
            </div>
          </td>
        </tr>
      )}
    </Fragment>
  );
}

interface BodyProps<T extends RowData> {
  loading?: boolean;
  error?: string;
  rows: RowOf<T>[];
  colCount: number;
  emptyMessage: string;
  density: Density;
  canExpand: boolean;
  expandedId: string | null;
  setExpandedId: (id: string | null) => void;
  renderExpanded?: (row: T) => ReactNode;
}

function messageRow(colCount: number, message: ReactNode) {
  return (
    <tbody>
      <tr><td colSpan={colCount} style={{ padding: 40, textAlign: 'center', color: 'var(--text-muted)' }}>{message}</td></tr>
    </tbody>
  );
}

function DataTableBody<T extends RowData>({ loading, error, rows, colCount, emptyMessage, density, canExpand, expandedId, setExpandedId, renderExpanded }: Readonly<BodyProps<T>>) {
  if (loading) return messageRow(colCount, 'Loading...');
  if (error) return messageRow(colCount, <span role="alert" style={{ color: 'var(--error)' }}>{error}</span>);
  if (rows.length === 0) return messageRow(colCount, emptyMessage);
  return (
    <tbody>
      {rows.map((row) => (
        <TableRow key={row.id} row={row} density={density} canExpand={canExpand}
          expandedId={expandedId} setExpandedId={setExpandedId}
          renderExpanded={renderExpanded} colCount={colCount} />
      ))}
    </tbody>
  );
}

export function DataTable<T extends RowData = any>({
  data, columns, loading, error, emptyMessage = 'No data', getRowId, renderExpanded,
  manualPagination, rowCount, pageIndex = 0, pageSize = 50, onPageChange,
}: Readonly<DataTableProps<T>>) {
  const [sorting, setSorting] = useState<SortingState>([]);
  const [density, setDensity] = useState<Density>('normal');
  const [expandedId, setExpandedId] = useState<string | null>(null);

  const expandCol: Column<T> | undefined = renderExpanded ? {
    id: '_exp',
    header: '',
    cell: ({ row }) => <ExpandChevron expanded={expandedId === row.id} />,
    size: 28,
  } : undefined;

  const allCols = expandCol ? [expandCol, ...columns] : columns;

  // Stable per-row id: use the provided getRowId, else the row index so rows
  // without an `id` field (e.g. history call records) never collide.
  const table = useTable({
    features: tableFeatures,
    data, columns: allCols,
    getRowId: getRowId ? ((row) => getRowId(row)) : ((_row, index) => String(index)),
    // With server-side pagination the table holds only one page, so a client sort
    // would reorder just that page while presenting itself as a global sort. Turn
    // interactive sorting off in that mode rather than mislead.
    enableSorting: !manualPagination,
    state: {
      sorting,
      ...(manualPagination ? { pagination: { pageIndex, pageSize } } : {}),
    },
    onSortingChange: setSorting,
    ...(manualPagination
      ? {
          manualPagination: true,
          rowCount: rowCount ?? 0,
          onPaginationChange: (updater) => {
            const next = typeof updater === 'function' ? updater({ pageIndex, pageSize }) : updater;
            onPageChange?.(next.pageIndex);
          },
        }
      : { initialState: { pagination: { pageIndex: 0, pageSize: 50 } } }),
  });

  const handleDensity = useCallback(() => {
    const m: Record<string, Density> = { compact: 'normal', normal: 'comfortable', comfortable: 'compact' };
    setDensity(m[density]);
  }, [density]);

  const rows = table.getRowModel().rows;

  // Collapse the expanded row when its id is no longer present (data reloaded,
  // filtered, or paged) so the expansion never sticks to a different record.
  const rowIds = useMemo(() => new Set(rows.map((r) => r.id)), [rows]);
  useEffect(() => {
    if (expandedId !== null && !rowIds.has(expandedId)) setExpandedId(null);
  }, [rowIds, expandedId]);

  return (
    <div style={{ display: 'flex', flexDirection: 'column', gap: 8 }}>
      <div style={{ overflowX: 'auto' }}>
        <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: 14 }}>
          <TableHead table={table} />
          <DataTableBody loading={loading} error={error} rows={rows} colCount={allCols.length}
            emptyMessage={emptyMessage} density={density} canExpand={!!renderExpanded}
            expandedId={expandedId} setExpandedId={setExpandedId}
            renderExpanded={renderExpanded} />
        </table>
      </div>

      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', padding: '4px 0' }}>
        <button type="button" onClick={handleDensity} className="btn btn-sm">
          {density}
        </button>
        {table.getPageCount() > 1 && (
        <div style={{ display: 'flex', gap: 8, fontSize: 12, color: 'var(--text-muted)' }}>
          <button type="button" onClick={() => table.setPageIndex(0)} disabled={!table.getCanPreviousPage()} style={pageBtn}>««</button>
          <button type="button" onClick={() => table.previousPage()} disabled={!table.getCanPreviousPage()} style={pageBtn}>«</button>
          <span>Page {table.state.pagination.pageIndex + 1} of {table.getPageCount()}</span>
          <button type="button" onClick={() => table.nextPage()} disabled={!table.getCanNextPage()} style={pageBtn}>»</button>
          <button type="button" onClick={() => table.setPageIndex(table.getPageCount() - 1)} disabled={!table.getCanNextPage()} style={pageBtn}>»»</button>
        </div>
        )}
      </div>
    </div>
  );
}

const pageBtn: CSSProperties = {
  minWidth: 36, minHeight: 36, padding: '4px 8px', fontSize: 13, borderRadius: 'var(--radius)',
  border: '1px solid var(--border)', background: 'var(--bg-secondary)',
  color: 'var(--text-secondary)', cursor: 'pointer',
};
