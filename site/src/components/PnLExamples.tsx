"use client";

import { useId, useState } from "react";
import rawData from "@/lib/pnl-aapl-data.json";

interface LegInfo {
  type: "stock" | "option";
  optionType?: "call" | "put";
  quantity: number;
  strike?: number;
  days?: number;
  expirationDate?: string;
  impliedVolatility?: number;
  entryPrice: number;
}

interface CurveSummary {
  pnlAtCurrentSpot: number;
  breakEvens: number[];
  method: string;
  complete: boolean;
  maxProfit: string;
  maxLoss: string;
  profitRegions: string;
  lossRegions: string;
  minSampled: number;
  maxSampled: number;
  points: [number, number][];
}

interface StrategyEntry {
  id: string;
  name: string;
  horizon: string;
  totalEntryCost: number;
  priceRange: { min: number; max: number };
  legs: LegInfo[];
  reference: CurveSummary;
  current: CurveSummary;
  ivUp25: [number, number][];
  ivDown25: [number, number][];
}

interface AAPLDataset {
  symbol: string;
  spot: number;
  asOfISO: string;
  riskFreeRate: number;
  dividendYield: number;
  strategies: StrategyEntry[];
}

const DATA = rawData as unknown as AAPLDataset;

const money = (v: number) =>
  (v < -1e-9 ? "-$" : "$") +
  Math.abs(v).toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 });

const signedMoney = (v: number) =>
  (v > 1e-9 ? "+" : v < -1e-9 ? "-" : "") +
  "$" +
  Math.abs(v).toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 });

function StaticPnLChart({
  title,
  series,
  spot,
  breakEvens = [],
}: {
  title: string;
  series: { label: string; color: string; dashed?: boolean; points: [number, number][] }[];
  spot: number;
  breakEvens?: number[];
}) {
  const clipBase = useId().replace(/:/g, "");
  const width = 680;
  const height = 230;
  const pad = { left: 66, right: 18, top: 20, bottom: 36 };
  const plotW = width - pad.left - pad.right;
  const plotH = height - pad.top - pad.bottom;

  const allPts = series.flatMap((s) => s.points);
  const minX = Math.min(...allPts.map((p) => p[0]));
  const maxX = Math.max(...allPts.map((p) => p[0]));
  const rawMinY = Math.min(0, ...allPts.map((p) => p[1]));
  const rawMaxY = Math.max(0, ...allPts.map((p) => p[1]));
  const spanY = Math.max(rawMaxY - rawMinY, 1);
  const minY = rawMinY - spanY * 0.08;
  const maxY = rawMaxY + spanY * 0.08;

  const sx = (x: number) => pad.left + ((x - minX) / (maxX - minX || 1)) * plotW;
  const sy = (y: number) => pad.top + (1 - (y - minY) / (maxY - minY || 1)) * plotH;
  const zeroY = sy(0);
  const spotX = sx(spot);

  const primary = series[0].points;
  const linePath = (pts: [number, number][]) =>
    pts.map((p, i) => `${i === 0 ? "M" : "L"}${sx(p[0]).toFixed(2)},${sy(p[1]).toFixed(2)}`).join(" ");
  const areaPath =
    `M${sx(primary[0][0]).toFixed(2)},${zeroY.toFixed(2)} ` +
    primary.map((p) => `L${sx(p[0]).toFixed(2)},${sy(p[1]).toFixed(2)}`).join(" ") +
    ` L${sx(primary[primary.length - 1][0]).toFixed(2)},${zeroY.toFixed(2)} Z`;

  return (
    <figure className="my-3">
      <svg
        role="img"
        aria-label={title}
        viewBox={`0 0 ${width} ${height}`}
        className="w-full rounded border border-gray-200 bg-white"
      >
        <defs>
          <clipPath id={`${clipBase}-pos`}>
            <rect x={pad.left} y={pad.top} width={plotW} height={Math.max(0, zeroY - pad.top)} />
          </clipPath>
          <clipPath id={`${clipBase}-neg`}>
            <rect x={pad.left} y={zeroY} width={plotW} height={Math.max(0, pad.top + plotH - zeroY)} />
          </clipPath>
        </defs>

        {/* Profit / Loss shaded fills on primary series */}
        <path d={areaPath} fill="#16a34a" fillOpacity={0.14} clipPath={`url(#${clipBase}-pos)`} />
        <path d={areaPath} fill="#dc2626" fillOpacity={0.14} clipPath={`url(#${clipBase}-neg)`} />

        {/* Zero P&L axis & current spot marker */}
        <line x1={pad.left} y1={zeroY} x2={pad.left + plotW} y2={zeroY} stroke="#94a3b8" strokeWidth={1} />
        {spot >= minX && spot <= maxX && (
          <line
            x1={spotX}
            y1={pad.top}
            x2={spotX}
            y2={pad.top + plotH}
            stroke="#64748b"
            strokeDasharray="4 4"
            strokeWidth={1}
          />
        )}

        {/* Curves */}
        {series.map((s, idx) => (
          <path
            key={s.label}
            d={linePath(s.points)}
            fill="none"
            stroke={s.color}
            strokeWidth={idx === 0 ? 2.2 : 1.5}
            strokeDasharray={s.dashed ? "5 4" : undefined}
          />
        ))}

        {/* Break-even markers */}
        {breakEvens
          .filter((be) => be >= minX && be <= maxX)
          .map((be, idx) => (
            <circle
              key={idx}
              cx={sx(be)}
              cy={zeroY}
              r={4.5}
              fill="#facc15"
              stroke="#0f172a"
              strokeWidth={1.2}
            />
          ))}

        {/* Axis labels */}
        <g fontSize={11} fill="#475569" fontFamily="ui-monospace, SFMono-Regular, Menlo, monospace">
          <text x={pad.left - 6} y={pad.top + 10} textAnchor="end">
            {signedMoney(rawMaxY)}
          </text>
          <text x={pad.left - 6} y={zeroY + 4} textAnchor="end">
            $0
          </text>
          <text x={pad.left - 6} y={pad.top + plotH} textAnchor="end">
            {signedMoney(rawMinY)}
          </text>
          <text x={pad.left} y={height - 10}>
            {money(minX)}
          </text>
          {spot >= minX && spot <= maxX && (
            <text x={spotX} y={height - 10} textAnchor="middle">
              Spot {money(spot)}
            </text>
          )}
          <text x={pad.left + plotW} y={height - 10} textAnchor="end">
            {money(maxX)}
          </text>
        </g>
      </svg>
      {series.length > 1 && (
        <figcaption className="mt-1 flex flex-wrap gap-4 text-xs text-gray-600">
          {series.map((s) => (
            <span key={s.label} className="inline-flex items-center gap-1.5">
              <span className="inline-block h-2.5 w-2.5 rounded-full" style={{ backgroundColor: s.color }} />
              {s.label}
            </span>
          ))}
        </figcaption>
      )}
    </figure>
  );
}

function buildGoSnippet(s: StrategyEntry): string {
  const legLines = s.legs.map((l) => {
    if (l.type === "stock") {
      return `\t\t{Type: pnl.LegTypeStock, Quantity: ${l.quantity}, EntryPrice: ${l.entryPrice}},`;
    }
    const optConst = l.optionType === "call" ? "floe.Call" : "floe.Put";
    return (
      `\t\t{\n` +
      `\t\t\tType:                pnl.LegTypeOption,\n` +
      `\t\t\tOptionType:          ${optConst},\n` +
      `\t\t\tQuantity:            ${l.quantity},\n` +
      `\t\t\tStrike:              ${l.strike},\n` +
      `\t\t\tExpirationTimestamp: asOf + ${l.days}*dayMs,\n` +
      `\t\t\tImpliedVolatility:   pnl.Float64(${l.impliedVolatility}),\n` +
      `\t\t\tEntryPrice:          ${l.entryPrice},\n` +
      `\t\t},`
    );
  });

  return [
    `package main`,
    ``,
    `import (`,
    `\t"fmt"`,
    `\t"time"`,
    ``,
    `\tfloe "github.com/FullStackCraft/floe-go"`,
    `\t"github.com/FullStackCraft/floe-go/pnl"`,
    `)`,
    ``,
    `func main() {`,
    `\tconst dayMs int64 = 86_400_000`,
    `\tasOf := time.Date(2026, 11, 30, 21, 0, 0, 0, time.UTC).UnixMilli()`,
    `\tmarket := pnl.PnLMarketContext{`,
    `\t\tSpot:          ${DATA.spot},`,
    `\t\tAsOfTimestamp: asOf,`,
    `\t\tRiskFreeRate:  ${DATA.riskFreeRate},`,
    `\t\tDividendYield: ${DATA.dividendYield},`,
    `\t}`,
    `\tposition := pnl.PnLPosition{`,
    `\t\tID:     "${s.id}",`,
    `\t\tSymbol: "AAPL",`,
    `\t\tLegs: []pnl.PnLLeg{`,
    ...legLines,
    `\t\t},`,
    `\t}`,
    ``,
    `\tprepared, err := pnl.PreparePnLPosition(position, market)`,
    `\tif err != nil {`,
    `\t\tpanic(err)`,
    `\t}`,
    `\texpiry, _ := prepared.CalculateCurve(&pnl.PnLCurveOptions{`,
    `\t\tPnLScenario: pnl.PnLScenario{EvaluationTimestamp: prepared.EarliestExpiration},`,
    `\t})`,
    `\tcurrent, _ := prepared.CalculateCurve(nil)`,
    `\tfmt.Printf("${s.id} break-evens: %v | current P&L: %.2f\\n", expiry.BreakEvens.Prices, current.PnLAtCurrentSpot)`,
    `}`,
  ].join("\n");
}

function StatsTable({ s }: { s: StrategyEntry }) {
  const refLabel = s.horizon === "frontExpiration" ? "Front-leg expiration" : "Expiration payoff";
  const rows = [
    [
      "Net entry cost / credit",
      `${money(s.totalEntryCost)} (${s.totalEntryCost < 0 ? "credit" : "debit"})`,
    ],
    [
      `${refLabel} break-evens`,
      s.reference.breakEvens.length
        ? `${s.reference.breakEvens.map(money).join(", ")} (${s.reference.method})`
        : "None",
    ],
    ["Max profit (lifetime)", `${s.reference.maxProfit} (${s.reference.profitRegions})`],
    ["Max loss (lifetime)", `${s.reference.maxLoss} (${s.reference.lossRegions})`],
    [
      "Sampled range at horizon",
      `${signedMoney(s.reference.minSampled)} to ${signedMoney(s.reference.maxSampled)}`,
    ],
  ];

  return (
    <div className="overflow-x-auto my-3">
      <table className="min-w-full text-sm">
        <tbody>
          {rows.map(([k, v]) => (
            <tr key={k} className="border-b border-gray-100">
              <th className="py-1.5 pr-4 text-left font-medium text-gray-600">{k}</th>
              <td className="py-1.5 font-mono text-gray-900">{v}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

export function PnLExamples() {
  const [selectedId, setSelectedId] = useState("LC");
  const [showAll, setShowAll] = useState(false);

  const strategy = DATA.strategies.find((s) => s.id === selectedId) ?? DATA.strategies[0];
  const refTitle =
    strategy.horizon === "frontExpiration"
      ? "Payoff at front-leg expiration"
      : "Expiration payoff";

  return (
    <section className="mt-10 border-t border-gray-200 pt-8 space-y-6">
      <div>
        <h2 className="font-mono text-2xl font-bold mb-2">AAPL Strategy Gallery (18 Strategies)</h2>
        <p className="text-gray-600 text-sm">
          Precomputed directly with <code className="bg-gray-100 px-1 rounded">floe-go/pnl</code> around the
          AAPL {money(DATA.spot)} reference close ({DATA.asOfISO}, risk-free rate 4.0%, dividend yield 0.4%).
          Green and red shading mark profit and loss, the dashed vertical line marks spot, and yellow dots mark
          break-evens.
        </p>
      </div>

      <div className="flex flex-wrap items-center gap-3">
        <label htmlFor="go-strategy-select" className="text-sm font-medium text-gray-700">
          Strategy:
        </label>
        <select
          id="go-strategy-select"
          value={selectedId}
          onChange={(e) => setSelectedId(e.target.value)}
          className="rounded border border-gray-300 bg-white px-3 py-1.5 text-sm font-medium text-gray-900"
        >
          {DATA.strategies.map((s) => (
            <option key={s.id} value={s.id}>
              {s.id} · {s.name}
            </option>
          ))}
        </select>
      </div>

      <div className="overflow-x-auto">
        <table className="min-w-full text-sm border border-gray-200 rounded">
          <thead className="bg-gray-50 text-left text-gray-600">
            <tr>
              <th className="px-3 py-2">Leg</th>
              <th className="px-3 py-2">Quantity</th>
              <th className="px-3 py-2">Strike</th>
              <th className="px-3 py-2">Expiration (UTC)</th>
              <th className="px-3 py-2">IV</th>
              <th className="px-3 py-2">Entry / unit</th>
            </tr>
          </thead>
          <tbody>
            {strategy.legs.map((l, idx) => (
              <tr key={idx} className="border-t border-gray-200 font-mono text-xs">
                <td className="px-3 py-2">{l.type === "option" ? l.optionType : "stock"}</td>
                <td className="px-3 py-2">{l.quantity > 0 ? `+${l.quantity}` : l.quantity}</td>
                <td className="px-3 py-2">{l.strike ? money(l.strike) : "—"}</td>
                <td className="px-3 py-2">{l.expirationDate ?? "—"}</td>
                <td className="px-3 py-2">
                  {l.impliedVolatility !== undefined ? `${(l.impliedVolatility * 100).toFixed(1)}%` : "—"}
                </td>
                <td className="px-3 py-2">{money(l.entryPrice)}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>

      <StatsTable s={strategy} />

      <div className="space-y-6">
        <div>
          <h3 className="font-mono text-lg font-semibold">{refTitle}</h3>
          <StaticPnLChart
            title={`${strategy.name} ${refTitle}`}
            spot={DATA.spot}
            breakEvens={strategy.reference.breakEvens}
            series={[{ label: refTitle, color: "#0f172a", points: strategy.reference.points }]}
          />
        </div>

        <div>
          <h3 className="font-mono text-lg font-semibold">Current theoretical P&amp;L &amp; IV sensitivity</h3>
          <StaticPnLChart
            title={`${strategy.name} theoretical and IV sensitivity`}
            spot={DATA.spot}
            breakEvens={strategy.current.breakEvens}
            series={[
              { label: "Baseline IV", color: "#00ADD8", points: strategy.current.points },
              { label: "IV +25 pts", color: "#7c3aed", dashed: true, points: strategy.ivUp25 },
              { label: "IV −25 pts", color: "#ea580c", dashed: true, points: strategy.ivDown25 },
            ]}
          />
        </div>
      </div>

      <details className="rounded border border-gray-200 bg-gray-50 p-4">
        <summary className="cursor-pointer font-mono text-sm font-semibold text-gray-800">
          Go code for {strategy.id} · {strategy.name}
        </summary>
        <pre className="mt-3 overflow-x-auto rounded bg-[#0b1720] p-4 text-xs leading-5 text-[#d7e7ef]">
          <code>{buildGoSnippet(strategy)}</code>
        </pre>
      </details>

      <details
        className="rounded border border-gray-200 bg-white p-4"
        onToggle={(e) => setShowAll(e.currentTarget.open)}
      >
        <summary className="cursor-pointer font-mono text-sm font-semibold text-gray-800">
          All {DATA.strategies.length} strategies — static payoff diagrams
        </summary>
        {showAll && (
          <div className="mt-6 grid grid-cols-1 md:grid-cols-2 gap-6">
            {DATA.strategies.map((item) => (
              <div key={item.id} className="rounded border border-gray-200 p-4">
                <h4 className="font-mono text-sm font-bold">
                  {item.id} · {item.name}
                </h4>
                <p className="text-xs text-gray-500 mt-0.5">
                  Break-evens:{" "}
                  {item.reference.breakEvens.length ? item.reference.breakEvens.map(money).join(", ") : "None"} ·
                  Max profit: {item.reference.maxProfit} · Max loss: {item.reference.maxLoss}
                </p>
                <StaticPnLChart
                  title={`${item.name} payoff`}
                  spot={DATA.spot}
                  breakEvens={item.reference.breakEvens}
                  series={[
                    { label: "Horizon", color: "#0f172a", points: item.reference.points },
                    { label: "Current", color: "#00ADD8", dashed: true, points: item.current.points },
                  ]}
                />
              </div>
            ))}
          </div>
        )}
      </details>
    </section>
  );
}
