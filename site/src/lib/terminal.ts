// Sample rows for the hero terminal, laid out the way the TUI prints them
// (see tui.go renderRow and format.go entryLine). Version sizes are close to
// real ones (big plugins reach ~350 MB per version); the summary line is
// computed from the rows so the numbers always add up.

export type Tone = "fg" | "muted" | "green" | "yellow" | "cursor";
export interface Segment {
  text: string;
  tone: Tone;
  bold?: boolean;
}
export type Line = Segment[];

export type Kind = "installed" | "old" | "temp";
export interface Version {
  version: string;
  mb: number;
  kind: Kind;
  note: string;
  cursor?: boolean;
}
export interface Group {
  title: string;
  temp?: boolean;
  versions: Version[];
}

const VERSION_COL = 14;
const SIZE_COL = 9;
const WIDTH = 78;
const BYTES_PER_MB = 1_000_000;
const UNITS = ["B", "KB", "MB", "GB", "TB"];

const installed = (version: string, mb: number, inUse = false): Version => ({
  version,
  mb,
  kind: "installed",
  note: inUse ? "installed · in use" : "installed",
});
const old = (version: string, mb: number, age: string, cursor = false): Version => ({
  version,
  mb,
  kind: "old",
  note: `old · orphaned ${age} ago`,
  cursor,
});

// Fictional plugins: the demo must not reveal anyone's real plugin list.
export const demoGroups: Group[] = [
  {
    title: "media-tools/video-studio",
    versions: [
      installed("2.4.1", 358.2, true),
      old("2.4.0", 356.9, "2d", true),
      old("2.3.2", 355.7, "6d"),
      old("2.3.0", 352.1, "12d"),
      old("2.2.5", 349.8, "19d"),
      old("2.2.1", 346.0, "27d"),
      old("2.1.0", 341.5, "34d"),
    ],
  },
  {
    title: "community/skill-pack",
    versions: [
      installed("1.8.0", 24.4, true),
      old("1.7.3", 24.1, "3d"),
      old("1.7.0", 23.6, "16d"),
      old("1.6.2", 22.8, "41d"),
    ],
  },
  {
    title: "devtools/browser-mcp",
    versions: [installed("3.2.0", 15.9), old("3.1.4", 15.7, "9d"), old("3.0.0", 15.2, "30d")],
  },
  {
    title: "(temp) temp_subdir_1794812345678_qz7mnb.clone",
    temp: true,
    versions: [{ version: "—", mb: 349.6, kind: "temp", note: "temp · leftover temp clone" }],
  },
];

// Same output as format.go formatBytes: decimal units, one decimal place.
export const formatBytes = (bytes: number): string => {
  let value = bytes;
  let unit = 0;
  while (value >= 1000 && unit < UNITS.length - 1) {
    value /= 1000;
    unit++;
  }
  return unit === 0 ? `${bytes} B` : `${value.toFixed(1)} ${UNITS[unit]}`;
};

export const toBytes = (mb: number): number => Math.round(mb * BYTES_PER_MB);

const versionLine = (v: Version): Line => {
  const deletable = v.kind !== "installed";
  const box = deletable ? "[x]" : " - ";
  const pointer = v.cursor ? "❯" : " ";
  const text = `  ${pointer} ${box} ${v.version.padEnd(VERSION_COL)} ${formatBytes(toBytes(v.mb)).padStart(SIZE_COL)}  ${v.note}`;
  if (v.cursor) return [{ text: text.padEnd(WIDTH), tone: "cursor" }];
  return [{ text, tone: deletable ? "yellow" : "green" }];
};

const groupLine = (g: Group): Line =>
  g.temp
    ? [{ text: ` ${g.title}`, tone: "fg", bold: true }]
    : [
        { text: ` ${g.title}`, tone: "fg", bold: true },
        { text: `  ${g.versions.length} version(s)`, tone: "muted" },
      ];

const all = demoGroups.flatMap((g) => g.versions);
const suggested = all.filter((v) => v.kind !== "installed");
const sum = (vs: Version[]): string => formatBytes(vs.reduce((n, v) => n + toBytes(v.mb), 0));

const rule: Line = [{ text: ` ${"─".repeat(WIDTH - 1)}`, tone: "muted" }];

export const terminalLines: Line[] = [
  [
    { text: " Claude plugin cache prune", tone: "fg", bold: true },
    { text: "  ~/.claude/plugins/cache", tone: "muted" },
  ],
  [
    { text: " Total ", tone: "fg" },
    { text: sum(all), tone: "fg", bold: true },
    { text: " · reclaimable ", tone: "fg" },
    { text: sum(suggested), tone: "yellow", bold: true },
    { text: " · selected ", tone: "fg" },
    { text: String(suggested.length), tone: "fg", bold: true },
    { text: ` (${sum(suggested)})`, tone: "fg" },
  ],
  rule,
  ...demoGroups.flatMap((g) => [groupLine(g), ...g.versions.map(versionLine)]),
  rule,
  [{ text: " ↑↓/jk move · space select · a select old · n none · enter/d delete · q quit", tone: "muted" }],
];
