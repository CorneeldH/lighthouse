export function Badge({ label, count }) {
  return (
    <span className="badge">
      {label}: {count > 0 ? <strong>{count}</strong> : <em>none</em>}
    </span>
  );
}
