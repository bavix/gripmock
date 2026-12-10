import { useMemo } from 'react';
import { AreaChart, Area, XAxis, YAxis, Tooltip, ResponsiveContainer, CartesianGrid, Legend } from 'recharts';
import { bucketCalls } from './buckets';
import type { CallRecord } from '../../lib/types';

const SERIES = { ok: 'var(--accent-text)', errors: 'var(--error)', grid: 'var(--border)', text: 'var(--text-muted)' };

export default function CallsTrend({ records }: { records: CallRecord[] }) {
  const data = useMemo(() => bucketCalls(records), [records]);
  const empty = records.length === 0;

  return (
    <div className="card">
      <div className="card-header">Calls per minute</div>
      <div style={{ padding: '10px 6px 4px', height: 180 }}>
        {empty ? (
          <div className="empty" style={{ padding: 24 }}>No calls recorded yet.</div>
        ) : (
          <ResponsiveContainer width="100%" height="100%">
            <AreaChart data={data} margin={{ top: 4, right: 12, left: -18, bottom: 0 }}>
              <CartesianGrid stroke={SERIES.grid} strokeDasharray="0" vertical={false} />
              <XAxis dataKey="label" tick={{ fontSize: 10, fill: SERIES.text }} tickLine={false} axisLine={{ stroke: SERIES.grid }} minTickGap={28} />
              <YAxis allowDecimals={false} tick={{ fontSize: 10, fill: SERIES.text }} tickLine={false} axisLine={false} width={34} />
              <Tooltip
                cursor={{ stroke: SERIES.text, strokeWidth: 1 }}
                contentStyle={{ background: 'var(--bg-elevated)', border: '1px solid var(--border)', borderRadius: 8, fontSize: 12, color: 'var(--text)' }}
                labelStyle={{ color: 'var(--text-muted)' }}
              />
              <Legend wrapperStyle={{ fontSize: 11.5 }} iconType="plainline" />
              <Area type="monotone" dataKey="ok" name="OK" stroke={SERIES.ok} strokeWidth={2} fill={SERIES.ok} fillOpacity={0.12} dot={false} isAnimationActive={false} />
              <Area type="monotone" dataKey="errors" name="Errors" stroke={SERIES.errors} strokeWidth={2} fill={SERIES.errors} fillOpacity={0.12} dot={false} isAnimationActive={false} />
            </AreaChart>
          </ResponsiveContainer>
        )}
      </div>
    </div>
  );
}
