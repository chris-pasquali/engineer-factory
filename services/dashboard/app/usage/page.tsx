import { usage } from "../../lib/fixtures";

export default function UsagePage() {
  const total = usage.reduce((n, row) => n + row.usd, 0);
  return (
    <>
      <h1>Usage and cost</h1>
      <p>Self-hosted models stay at $0 and still count tokens. Sample total ${total.toFixed(2)}.</p>
      <table>
        <thead><tr><th>Provider</th><th>Model</th><th>Tokens</th><th>USD</th></tr></thead>
        <tbody>
          {usage.map((row) => (
            <tr key={row.model}>
              <td>{row.provider}</td>
              <td>{row.model}</td>
              <td>{row.tokens}</td>
              <td>{row.usd.toFixed(2)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
}
