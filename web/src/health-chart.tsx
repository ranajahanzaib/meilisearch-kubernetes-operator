import {
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
export default function HealthChart({
  points,
}: {
  points: { time: number; healthy: number; notReady: number }[];
}) {
  return (
    <ResponsiveContainer width="100%" height="100%">
      <LineChart data={points}>
        <XAxis
          dataKey="time"
          tickFormatter={(v) => new Date(v).toLocaleTimeString()}
        />
        <YAxis allowDecimals={false} />
        <Tooltip
          labelFormatter={(v) => new Date(Number(v)).toLocaleTimeString()}
        />
        <Line dataKey="healthy" stroke="#58d5a2" dot={false} />
        <Line dataKey="notReady" stroke="#f5c276" dot={false} />
      </LineChart>
    </ResponsiveContainer>
  );
}
