import {
  Box,
  Column,
  Icon,
  RichText,
  Row,
  Spacer,
  Spinner,
  Text,
  defineVideo,
  parseSVG,
  type BoxShadow,
  type Child,
} from "motionscript"

// The landing page's demo video. Scene 1 fixes an email in Mail, scene 2
// translates a chat reply, and scene 3 dictates one. The end returns to
// the first scene's start so that the video loops.
//
// render.sh renders every export and encodes it for the page. To work on
// one, run `mos types scripts/demo` once for editor types, then:
//
//   mos preview scripts/demo/video.tsx --export dark
//   mos still scripts/demo/video.tsx --export light --frame 348 -o /tmp/demo.png

// ─── Script ──────────────────────────────────────────────────────────────────

const FPS = 60
const T = {
  s1: [0, 9.2] as [number, number],
  s2: [9.2, 18.6] as [number, number],
  s3: [18.6, 29.2] as [number, number],
  end: 29.6,

  // Scene 1: Mail.
  typeA: 0.5, typeB: 3.2, underline: 3.7, panel1: 4.9, replace1: 7.6,

  // Scene 2: #madrid-launch.
  type2A: 9.7, type2B: 11.3, selectAll: 11.8, summon2: 12.4, translate: 13.4,
  stream: 13.8, streamEnd: 14.8, replace2: 16.4, send2: 17.3,

  // Scene 3: a direct message.
  openDM: 19.1, summon3: 19.8, listen: 20.8, stop: 24.4, landed: 25.0,
  fix3: 25.8, fixed3: 26.3, replace3: 27.2, send3: 27.8,
}

const MAIL_SOURCE =
  "Hi Sarah, the report will be ready in friday. Me and the team has been working on it all week, so it should be much more better than the last one. Let me know if you have any question."
const MAIL_FIXED =
  "Hi Sarah, the report will be ready on Friday. The team and I have been working on it all week, so it should be much better than the last one. Let me know if you have any questions."

const CHAT_INCOMING = "¡Hola! ¿Podrías enviar el contrato actualizado mañana por la mañana? Gracias."
const CHAT_REPLY = "Sure! I'll send the updated contract tomorrow morning. Have a great weekend."
const CHAT_SPANISH = "¡Claro! Enviaré el contrato actualizado mañana por la mañana. ¡Que tengas un buen fin de semana!"

const DM_INCOMING = "Hey! Quick update on the v2.0 release before standup?"
const DM_CLEAN = "Hey Alex, we just shipped v2.0 and fixed the slow startup bug. We're ready to roll out on Monday."

type DiffPiece = { kind: "same" | "del" | "add"; text: string }

const MAIL_DIFF: DiffPiece[] = [
  { kind: "same", text: "Hi Sarah, the report will be ready " },
  { kind: "del", text: "in friday" },
  { kind: "add", text: "on Friday" },
  { kind: "same", text: ". " },
  { kind: "del", text: "Me" },
  { kind: "add", text: "The team" },
  { kind: "same", text: " and " },
  { kind: "del", text: "the team has" },
  { kind: "add", text: "I have" },
  { kind: "same", text: " been working on it all week, so it should be much " },
  { kind: "del", text: "more" },
  { kind: "same", text: " better than the last one. Let me know if you have any " },
  { kind: "del", text: "question" },
  { kind: "add", text: "questions" },
  { kind: "same", text: "." },
]

const MAIL_FIXED_RUNS: { text: string; added?: boolean }[] = [
  { text: "Hi Sarah, the report will be ready " },
  { text: "on Friday", added: true },
  { text: ". " },
  { text: "The team", added: true },
  { text: " and " },
  { text: "I have", added: true },
  { text: " been working on it all week, so it should be much better than the last one. Let me know if you have any " },
  { text: "questions", added: true },
  { text: "." },
]

// Underlines placed beneath the mistaken phrases in Mail's body (padding 22, 24;
// 15.5px / 1.65 line height inside the 792px window).
const MAIL_UNDERLINES: { x: number; y: number; w: number }[] = [
  { x: 260, y: 44, w: 54 }, // in friday
  { x: 325, y: 44, w: 20 }, // Me
  { x: 380, y: 44, w: 90 }, // the team has
  { x: 91, y: 70, w: 35 },  // more
  { x: 506, y: 70, w: 55 }, // question
]

// What the user says in scene 3, word by word. Fillers are muted in the caption.
const SPOKEN: { word: string; filler?: boolean }[] = [
  { word: "Um,", filler: true }, { word: "so", filler: true }, { word: "hey" }, { word: "Alex," },
  { word: "we,", filler: true }, { word: "we" }, { word: "just" }, { word: "shipped" },
  { word: "v2.0" }, { word: "and," }, { word: "uh,", filler: true }, { word: "fixed" },
  { word: "the", filler: true }, { word: "the" }, { word: "slow" }, { word: "startup" },
  { word: "bug." }, { word: "We're," }, { word: "like,", filler: true }, { word: "ready" },
  { word: "to" }, { word: "roll" }, { word: "out" }, { word: "on" }, { word: "Monday." },
]

const CAPTIONS = [
  {
    title1: "Fix grammar",
    title2: "in any app.",
    body: "Fettle underlines mistakes as you type. Click one to see the fix and replace it in place.",
    note: "Works in Mail, Slack, Notes, Chrome, and most Mac apps.",
  },
  {
    title1: "Translate",
    title2: "in place.",
    body: "Select text, press ⌃⌥E, and get a natural translation in 40 languages.",
    note: "Keeps names, tone, and formatting.",
  },
  {
    title1: "Speak instead",
    title2: "of type.",
    body: "Dictate, and Fettle drops ums, repeats, and false starts and adds punctuation.",
    note: "Uses Apple's speech recognition, on-device when supported.",
  },
]

// ─── Math ────────────────────────────────────────────────────────────────────

const clamp01 = (x: number) => Math.min(1, Math.max(0, x))
const lerp = (a: number, b: number, t: number) => a + (b - a) * t
const prog = (t: number, a: number, b: number) => clamp01((t - a) / (b - a))
const outCubic = (t: number) => 1 - Math.pow(1 - t, 3)
const inOutCubic = (t: number) => (t < 0.5 ? 4 * t * t * t : 1 - Math.pow(-2 * t + 2, 3) / 2)
const fade = (t: number, a: number, b: number, d: number) => Math.min(prog(t, a, a + d), 1 - prog(t, b, b + d))
const on = (c: boolean) => (c ? 1 : 0)

function rgb(hex: string): [number, number, number] {
  const n = parseInt(hex.slice(1), 16)
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255]
}
const alpha = (hex: string, a: number) => {
  const [r, g, b] = rgb(hex)
  return `rgba(${r},${g},${b},${a})`
}

function typed(text: string, t: number, a: number, b: number): number {
  let p = prog(t, a, b)
  p = p + 0.015 * Math.sin(p * 37) * p * (1 - p) * 4
  return Math.round(clamp01(p) * text.length)
}

function caretOn(t: number, typingEnd: number): boolean {
  if (t < typingEnd + 0.1) return true
  return ((t - typingEnd) % 1 + 1) % 1 < 0.55
}

// ─── Theme ───────────────────────────────────────────────────────────────────

type Theme = ReturnType<typeof themeFor>

function themeFor(dark: boolean) {
  if (dark) {
    return {
      dark,
      bg: "#0f1115", text: "#eceef2", muted: "#98a0ae", faint: "#6b7280", line: "#2a2e38",
      win: "#1b1d23", winBar: "#22252c", winEdge: "rgba(255,255,255,0.09)",
      side: "#17191e", sideSel: "rgba(21,129,149,0.24)", sideSelText: "#e0f4f7",
      field: "#1f2229", fieldEdge: "#343844",
      selection: "rgba(64,120,220,0.55)", caret: "#eceef2",
      underline: "#ff453a", added: "#22c55e", addedAlpha: 0.28,
      keyBg: "#262a33", keyEdge: "#3a3f4b", keyText: "#eceef2",
      accent: "#47b8cc",
      winShadow: { y: 18, blur: 50, color: "rgba(0,0,0,0.55)" } as BoxShadow,
      // Fettle panel palette (matches internal/ui/theme.go)
      pBg: "#1e1e23", pSurface: "#27272e", pBorder: "rgba(255,255,255,0.12)",
      pText: "#f1f2f5", pTextSoft: "rgba(241,242,245,0.78)", pMuted: "#98a0ae",
      pAccent: "#158195", pAccentText: "#ffffff",
      delFg: "#fca5a5", delBg: "rgba(239,68,68,0.22)",
      addFg: "#86efac", addBg: "rgba(34,197,94,0.22)",
      panelShadows: [
        { y: 16, blur: 44, color: "rgba(0,0,0,0.6)" },
        { spread: 1, color: "rgba(255,255,255,0.12)" },
      ] as BoxShadow[],
    }
  }
  return {
    dark,
    bg: "#ffffff", text: "#14171d", muted: "#575f6d", faint: "#8a919e", line: "#e7e9ee",
    win: "#ffffff", winBar: "#f6f6f8", winEdge: "rgba(0,0,0,0.11)",
    side: "#f5f5f7", sideSel: "rgba(12,105,122,0.12)", sideSelText: "#074450",
    field: "#ffffff", fieldEdge: "#d9dce3",
    selection: "rgba(0,99,225,0.22)", caret: "#14171d",
    underline: "#ff3b30", added: "#22c55e", addedAlpha: 0.22,
    keyBg: "#ffffff", keyEdge: "#d4d7de", keyText: "#14171d",
    accent: "#0c697a",
    winShadow: { y: 18, blur: 50, color: "rgba(15,23,42,0.13)" } as BoxShadow,
    // Fettle panel palette (matches internal/ui/theme.go)
    pBg: "#ffffff", pSurface: "#f4f4f6", pBorder: "rgba(0,0,0,0.10)",
    pText: "#14171d", pTextSoft: "rgba(20,23,29,0.78)", pMuted: "#686e7a",
    pAccent: "#0c697a", pAccentText: "#ffffff",
    delFg: "#b91c1c", delBg: "rgba(239,68,68,0.15)",
    addFg: "#15803d", addBg: "rgba(34,197,94,0.17)",
    panelShadows: [
      { y: 18, blur: 48, color: "rgba(15,23,42,0.24)" },
    ] as BoxShadow[],
  }
}

// ─── Icons ───────────────────────────────────────────────────────────────────

const svg = (body: string) =>
  parseSVG(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">${body}</svg>`)

const nibIcon = svg(
  `<path d="M12 3.25 17.5 11.25 15.2 17H8.8L6.5 11.25z" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linejoin="round"/><path d="M12 3.6v6.2" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round"/><circle cx="12" cy="11.2" r="1.4" fill="currentColor"/><path d="M7.5 20.25h9" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round"/>`
)
const globeIcon = svg(
  `<circle cx="12" cy="12" r="8.75" fill="none" stroke="currentColor" stroke-width="1.75"/><path d="M3.5 12h17M12 3.25c2.3 2.4 3.5 5.3 3.5 8.75s-1.2 6.35-3.5 8.75c-2.3-2.4-3.5-5.3-3.5-8.75s1.2-6.35 3.5-8.75z" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linejoin="round"/>`
)
const penIcon = svg(
  `<path d="M4.75 19.25h4l10-10a2.12 2.12 0 0 0-3-3l-10 10zM13.75 8.25l2 2" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"/>`
)
const gearIcon = svg(
  `<circle cx="12" cy="12" r="3" fill="none" stroke="currentColor" stroke-width="1.75"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06A1.65 1.65 0 0 0 4.68 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06A1.65 1.65 0 0 0 9 4.68a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06A1.65 1.65 0 0 0 19.4 9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linejoin="round"/>`
)
const pinIcon = svg(
  `<path d="M8.5 3.75h7M9.75 3.75v5.5L6.5 13.5h11l-3.25-4.25v-5.5M12 13.5v6.75" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"/>`
)
const closeIcon = svg(
  `<path d="M6.5 6.5l11 11M17.5 6.5l-11 11" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round"/>`
)
const chevDnIcon = svg(
  `<path d="M17.5 9.25 12 14.75 6.5 9.25" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"/>`
)
const copyIcon = svg(
  `<rect x="8.5" y="8.5" width="11.5" height="11.5" rx="2.5" fill="none" stroke="currentColor" stroke-width="1.75"/><path d="M15.5 8.5V6.5a2.5 2.5 0 0 0-2.5-2.5H6.5A2.5 2.5 0 0 0 4 6.5V13a2.5 2.5 0 0 0 2.5 2.5h2" fill="none" stroke="currentColor" stroke-width="1.75"/>`
)
const replaceIcon = svg(
  `<path d="M19 5v6.5a3 3 0 0 1-3 3H5.5M9.5 10.5l-4 4 4 4" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"/>`
)
const micIcon = svg(
  `<rect x="8.75" y="2.75" width="6.5" height="11.5" rx="3.25" fill="none" stroke="currentColor" stroke-width="1.75"/><path d="M5.5 11a6.5 6.5 0 0 0 13 0M12 17.5v3.75" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round"/>`
)
const stopIcon = svg(`<rect x="7" y="7" width="10" height="10" rx="2.5" fill="currentColor"/>`)
const sendIcon = svg(`<path d="M4 12l16-8-6 16-2.5-6.5z" fill="currentColor"/>`)
const arrow = parseSVG(
  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 28 28"><path d="M8.2 4.6v17.2l4-3.9 2.6 6.1 3-1.3-2.6-6h5.7z" fill="#000" stroke="#fff" stroke-width="1.5" stroke-linejoin="round"/></svg>`
)

// ─── Stage geometry ──────────────────────────────────────────────────────────

const STAGE_W = 1200, STAGE_H = 600
const WIN_X = 372, WIN_Y = 40, WIN_W = 792, WIN_H = 520
const WIN_MID_X = WIN_X + WIN_W / 2

const MOBILE_W = 580, MOBILE_H = 640
const CAPTION_H = 170
const VIEW_W = MOBILE_W, VIEW_H = MOBILE_H - CAPTION_H

const PANEL_W = 560
const P1_X = 379, P1_Y = 212
const PANEL_SPANS: [number, number][] = [
  [T.panel1, T.replace1],
  [T.summon2, T.replace2],
  [T.summon3, T.replace3],
]
const panelAt = (scene: number): [number, number] =>
  scene === 0 ? [P1_X, P1_Y] : [WIN_MID_X - PANEL_W / 2, 70]

const LEVEL_RATE = 20
const LEVELS_N = 80

const abs = (left: number, top: number) => ({ position: "absolute" as const, left, top })

// ─── Pointer choreography ────────────────────────────────────────────────────

const MOVES: { at: number; x: number; y: number; click: boolean }[] = [
  { at: 0, x: 930, y: 470, click: false },
  { at: T.panel1 - 0.15, x: 659, y: 196, click: true },   // "in friday" in Mail
  { at: T.replace1 - 0.1, x: 874, y: 530, click: true },  // Replace (scene 1)
  { at: T.translate - 0.1, x: 690, y: 210, click: true }, // Translate (scene 2)
  { at: T.openDM - 0.1, x: 445, y: 325, click: true },    // Alex Rivera DM row
  { at: T.summon3 - 0.55, x: 760, y: 500, click: true },  // DM composer
  { at: T.listen - 0.1, x: 1012, y: 144, click: true },   // Mic icon
  { at: T.stop - 0.1, x: 1011, y: 152, click: true },     // Stop dictating button
  { at: T.fix3 - 0.1, x: 590, y: 210, click: true },      // Fix (scene 3)
  { at: T.replace3 - 0.1, x: 983, y: 334, click: true },  // Replace (scene 3)
  { at: T.end - 0.6, x: 930, y: 470, click: false },
]

function travel(dx: number, dy: number) {
  return 0.35 + Math.min(0.4, Math.hypot(dx, dy) / 1400)
}

function pointerAt(t: number) {
  let x = MOVES[0].x, y = MOVES[0].y, press = 0
  for (let i = 1; i < MOVES.length; i++) {
    const m = MOVES[i], from = MOVES[i - 1]
    const d = travel(m.x - from.x, m.y - from.y)
    if (t < m.at - d) break
    const p = inOutCubic(prog(t, m.at - d, m.at))
    x = lerp(from.x, m.x, p)
    y = lerp(from.y, m.y, p)
    if (m.click && t >= m.at) {
      press = Math.max(press, 1 - prog(t, m.at, m.at + 0.4))
    }
  }
  return { x, y, press }
}

// ─── Panel state snapshot ────────────────────────────────────────────────────

type Snap = {
  source: string
  action: "fix" | "translate"
  answer: boolean
  status: "idle" | "running" | "done"
  text: string
  changed: boolean
  dict: "idle" | "listening" | "writing"
  secs: number
  tick: number
  stopping: boolean
}

function snapAt(t: number): Snap {
  const closing = 0.2
  const empty: Snap = {
    source: "", action: "fix", answer: false, status: "idle", text: "",
    changed: false, dict: "idle", secs: 0, tick: 0, stopping: false,
  }
  if (t >= T.panel1 && t < T.replace1 + closing) {
    return {
      ...empty,
      source: MAIL_SOURCE, action: "fix", answer: true, status: "done",
      text: MAIL_FIXED, changed: true,
    }
  }
  if (t >= T.summon2 && t < T.replace2 + closing) {
    const sn: Snap = { ...empty, source: CHAT_REPLY, action: "translate" }
    if (t >= T.streamEnd) {
      sn.answer = true; sn.status = "done"; sn.text = CHAT_SPANISH
    } else if (t >= T.stream) {
      const words = CHAT_SPANISH.split(" ")
      const n = Math.max(1, Math.ceil(prog(t, T.stream, T.streamEnd) * words.length))
      sn.answer = true; sn.status = "running"; sn.text = words.slice(0, n).join(" ")
    } else if (t >= T.translate) {
      sn.answer = true; sn.status = "running"
    }
    return sn
  }
  if (t >= T.summon3 && t < T.replace3 + closing) {
    const sn: Snap = { ...empty, action: "fix" }
    if (t >= T.landed) {
      sn.source = DM_CLEAN
      if (t >= T.fixed3) {
        sn.answer = true; sn.status = "done"; sn.text = DM_CLEAN
      } else if (t >= T.fix3) {
        sn.answer = true; sn.status = "running"
      }
    } else if (t >= T.listen) {
      const end = Math.min(t, T.stop)
      sn.dict = t >= T.stop + 0.15 ? "writing" : "listening"
      sn.stopping = t >= T.stop && t < T.stop + 0.15
      sn.secs = Math.floor(end - T.listen)
      sn.tick = Math.floor((end - T.listen) * LEVEL_RATE)
    }
    return sn
  }
  return empty
}

function levels(tick: number): number[] {
  const out: number[] = new Array(LEVELS_N).fill(0)
  for (let i = 0; i < LEVELS_N; i++) {
    const k = tick - LEVELS_N + 1 + i
    if (k < 0) continue
    const tk = k / LEVEL_RATE
    const syl = 0.5 + 0.5 * Math.sin(tk * 2 * Math.PI * 3.7 + 1.4 * Math.sin(tk * 1.3))
    let phrase = 1
    for (const gap of [1.15, 2.55]) {
      const d = Math.abs(tk - gap)
      if (d < 0.22) phrase = 0.12 + 0.88 * (d / 0.22)
    }
    const raw = Math.sin(k * 12.9898) * 43758.5453
    const noise = Math.abs(raw - Math.trunc(raw))
    out[i] = clamp01(phrase * (0.12 + 0.88 * syl) * (0.45 + 0.55 * noise))
  }
  return out
}

// ─── Host Apps ───────────────────────────────────────────────────────────────

type Message = { who: string; initials: string; color: string; time: string; text: string }

const PRIYA_MSG: Message = {
  who: "Priya Shah", initials: "PS", color: "#0ea5e9", time: "10:02 AM",
  text: "Kickoff notes are in the shared folder. Thanks, everyone!",
}
const CARLOS_MSG: Message = {
  who: "Carlos Vega", initials: "CV", color: "#f97316", time: "10:24 AM", text: CHAT_INCOMING,
}
const ALEX_MSG: Message = {
  who: "Alex Rivera", initials: "AR", color: "#10b981", time: "10:31 AM", text: DM_INCOMING,
}
const myMsg = (text: string): Message => ({
  who: "Jordan Kim", initials: "JK", color: "#158195", time: "10:33 AM", text,
})

// ─── Demo ────────────────────────────────────────────────────────────────────

function demo(th: Theme, t: number, mobile: boolean): Child {
  const spans = [T.s1, T.s2, T.s3]

  function windowFrame(opacity: number, bar: Child, body: Child) {
    if (opacity <= 0) return null
    return (
      <Column
        {...abs(WIN_X, WIN_Y)}
        width={WIN_W}
        height={WIN_H}
        radius={12}
        background={th.win}
        borderWidth={1}
        borderColor={th.winEdge}
        shadow={th.winShadow}
        overflow="clip"
        opacity={opacity}
      >
        <Row
          width="100%"
          height={40}
          padding={[0, 16]}
          gap={8}
          align="center"
          background={th.winBar}
          borderWidth={[0, 0, 1, 0]}
          borderColor={th.line}
        >
          {["#ff5f57", "#febc2e", "#28c840"].map((c) => (
            <Box size={12} radius={6} background={c} />
          ))}
          <Row grow={1} justify="center" align="center" marginRight={52}>
            {bar}
          </Row>
        </Row>
        {body}
      </Column>
    )
  }

  function mail() {
    const showStart = t < T.s1[1] + 0.4
    const showLoop = t >= T.end - 0.6
    if (!showStart && !showLoop) return null

    const lt = showLoop ? 0 : t
    const opacity = showLoop ? prog(t, T.end - 0.5, T.end) : 1 - prog(t, T.s1[1] - 0.2, T.s1[1] + 0.2)
    const isFixed = lt >= T.replace1 + 0.1
    const showCaret = isFixed
      ? caretOn(lt, T.replace1 + 0.1)
      : lt >= T.typeA - 0.3 && caretOn(lt, T.typeB)
    const nTyped = typed(MAIL_SOURCE, lt, T.typeA, T.typeB)
    const underlineOpacity = isFixed ? 0 : prog(lt, T.underline, T.underline + 0.25)
    const addedOpacity = isFixed ? 1 - prog(lt, T.replace1 + 0.9, T.replace1 + 1.6) : 0

    const field = (label: string, value: string) => (
      <Row
        width="100%"
        height={38}
        padding={[0, 24]}
        gap={8}
        align="center"
        borderWidth={[0, 0, 1, 0]}
        borderColor={th.line}
      >
        <Text fontSize={13.5} color={th.faint}>{label}</Text>
        <Text fontSize={13.5} color={th.text}>{value}</Text>
      </Row>
    )

    return windowFrame(
      opacity,
      <Text fontSize={13} fontWeight={600} color={th.muted}>New Message</Text>,
      <Column width="100%" grow={1}>
        {field("To:", "Sarah Chen")}
        {field("Subject:", "Q3 report")}
        <Box width="100%" grow={1} padding={[22, 24]}>
          {isFixed ? (
            <RichText fontSize={15.5} lineHeight={1.65} color={th.text}>
              {MAIL_FIXED_RUNS.map((r) =>
                r.added && addedOpacity > 0 ? (
                  <Text textBackground={alpha(th.added, th.addedAlpha * addedOpacity)}>{r.text}</Text>
                ) : (
                  <Text>{r.text}</Text>
                )
              )}
              {showCaret ? <Text background={th.caret} padding={[0, 0.6]}>{"\u200a"}</Text> : null}
            </RichText>
          ) : (
            <RichText fontSize={15.5} lineHeight={1.65} color={th.text}>
              <Text>{MAIL_SOURCE.slice(0, nTyped)}</Text>
              {showCaret ? <Text background={th.caret} padding={[0, 0.6]}>{"\u200a"}</Text> : null}
            </RichText>
          )}
          {underlineOpacity > 0
            ? MAIL_UNDERLINES.map((u) => (
                <Box
                  {...abs(u.x, u.y)}
                  width={u.w}
                  height={2}
                  radius={1}
                  background={th.underline}
                  opacity={underlineOpacity}
                />
              ))
            : null}
        </Box>
      </Column>
    )
  }

  function messageRow(m: Message, anim?: { opacity: number; y: number }) {
    return (
      <Row width="100%" gap={12} align="start" opacity={anim?.opacity} y={anim?.y}>
        <Row size={36} radius={8} background={m.color} justify="center" align="center" shrink={0}>
          <Text fontSize={13} fontWeight="bold" color="#ffffff">{m.initials}</Text>
        </Row>
        <Column grow={1} gap={2}>
          <Row gap={8} align="end">
            <Text fontSize={14} fontWeight="bold" color={th.text}>{m.who}</Text>
            <Text fontSize={11.5} color={th.faint}>{m.time}</Text>
          </Row>
          <Text fontSize={14.5} lineHeight={1.45} color={th.text}>{m.text}</Text>
        </Column>
      </Row>
    )
  }

  function chat() {
    if (t < T.s1[1] - 0.2 || t >= T.end) return null
    const opacity = Math.min(prog(t, T.s1[1] - 0.2, T.s1[1] + 0.2), 1 - prog(t, T.end - 0.5, T.end))
    const dm = t >= T.openDM

    const item = (label: string, selected: boolean, dot?: string) => (
      <Row
        width="100%"
        height={28}
        padding={[0, 8]}
        gap={8}
        align="center"
        radius={6}
        background={selected ? th.sideSel : undefined}
      >
        {dot ? <Box size={8} radius={4} background={dot} /> : null}
        <Text fontSize={13.5} fontWeight={selected ? 600 : "normal"} color={selected ? th.sideSelText : th.muted}>
          {label}
        </Text>
      </Row>
    )

    const name = dm ? "Alex Rivera" : "# madrid-launch"
    const sub = dm ? "" : "4 members"
    const msgs = dm ? [ALEX_MSG] : [PRIYA_MSG, CARLOS_MSG]
    const pasted = dm ? T.replace3 + 0.1 : T.replace2 + 0.1
    const send = dm ? T.send3 : T.send2
    const reply = dm ? DM_CLEAN : CHAT_SPANISH
    const placeholder = dm ? "Message Alex Rivera" : "Message #madrid-launch"

    let compText = ""
    let compSelected = false
    let compCaret = false
    if (t < send) {
      if (t >= pasted) {
        compText = reply
        compCaret = caretOn(t, pasted)
      } else if (!dm && t >= T.selectAll) {
        compText = CHAT_REPLY
        compSelected = true
      } else if (!dm && t >= T.type2A) {
        compText = CHAT_REPLY.slice(0, typed(CHAT_REPLY, t, T.type2A, T.type2B))
        compCaret = caretOn(t, T.type2B)
      }
    }

    const sentAnim = t >= send ? (() => {
      const inn = outCubic(prog(t, send, send + 0.25))
      return { opacity: inn, y: 10 * (1 - inn) }
    })() : null

    return windowFrame(
      opacity,
      <Row
        width={300}
        height={24}
        radius={6}
        background={th.field}
        borderWidth={1}
        borderColor={th.line}
        justify="center"
        align="center"
      >
        <Text fontSize={12} color={th.faint}>Search Acme</Text>
      </Row>,
      <Row width="100%" grow={1}>
        <Column
          width={206}
          height="100%"
          padding={[14, 10]}
          gap={2}
          background={th.side}
          borderWidth={[0, 1, 0, 0]}
          borderColor={th.line}
        >
          <Text fontSize={16} fontWeight="bold" color={th.text} padding={[2, 8]} marginBottom={10}>
            Acme
          </Text>
          <Text fontSize={12} fontWeight="medium" color={th.faint} padding={[10, 8, 4, 8]}>Channels</Text>
          {item("# general", false)}
          {item("# design", false)}
          {item("# madrid-launch", !dm)}
          {item("# engineering", false)}
          <Text fontSize={12} fontWeight="medium" color={th.faint} padding={[10, 8, 4, 8]}>Direct messages</Text>
          {item("Alex Rivera", dm, "#10b981")}
          {item("Carlos Vega", false, "#10b981")}
          {item("Priya Shah", false, "#9ca3af")}
        </Column>

        <Column grow={1} height="100%">
          <Row
            width="100%"
            height={50}
            padding={[0, 20]}
            gap={10}
            align="center"
            borderWidth={[0, 0, 1, 0]}
            borderColor={th.line}
          >
            <Text fontSize={15} fontWeight="bold" color={th.text}>{name}</Text>
            {sub ? <Text fontSize={12.5} color={th.faint}>{sub}</Text> : null}
          </Row>

          <Column width="100%" grow={1} justify="end" padding={[0, 20, 6, 20]} gap={14} overflow="clip">
            <Row width="100%" align="center" gap={10}>
              <Box grow={1} height={1} background={th.line} />
              <Text fontSize={12} fontWeight="medium" color={th.faint}>Today</Text>
              <Box grow={1} height={1} background={th.line} />
            </Row>
            {msgs.map((m) => messageRow(m))}
            {sentAnim ? messageRow(myMsg(reply), sentAnim) : null}
          </Column>

          <Column width="100%" padding={[4, 20, 18, 20]}>
            <Column
              width="100%"
              minHeight={82}
              radius={10}
              background={th.field}
              borderWidth={1}
              borderColor={th.fieldEdge}
              padding={[12, 14, 8, 14]}
              gap={8}
            >
              {compText === "" ? (
                <Text fontSize={14.5} lineHeight={1.45} color={th.faint}>{placeholder}</Text>
              ) : compSelected ? (
                <RichText fontSize={14.5} lineHeight={1.45} color={th.text}>
                  <Text textBackground={th.selection}>{compText}</Text>
                </RichText>
              ) : (
                <RichText fontSize={14.5} lineHeight={1.45} color={th.text}>
                  <Text>{compText}</Text>
                  {compCaret ? <Text background={th.caret} padding={[0, 0.6]}>{"\u200a"}</Text> : null}
                </RichText>
              )}
              <Row width="100%" gap={14} align="center">
                {["+", "Aa", "@"].map((g) => (
                  <Text fontSize={13} fontWeight="medium" color={th.faint}>{g}</Text>
                ))}
                <Spacer />
                <Row
                  width={28}
                  height={24}
                  radius={6}
                  justify="center"
                  align="center"
                  background={compText !== "" ? "#16a34a" : th.line}
                >
                  <Icon src={sendIcon} size={14} color="#ffffff" />
                </Row>
              </Row>
            </Column>
          </Column>
        </Column>
      </Row>
    )
  }

  function fettlePanel() {
    let scene = 0, o = 0, inn = 0
    for (let i = 0; i < PANEL_SPANS.length; i++) {
      const sp = PANEL_SPANS[i]
      const f = fade(t, sp[0], sp[1], 0.14)
      if (f > 0) {
        scene = i
        o = f
        inn = outCubic(prog(t, sp[0], sp[0] + 0.18))
      }
    }
    if (o <= 0) return null

    const [px, py] = panelAt(scene)
    const sn = snapAt(t)

    const toolBtn = (ic: typeof gearIcon) => (
      <Row size={26} radius={7} justify="center" align="center">
        <Icon src={ic} size={14} color={th.pMuted} />
      </Row>
    )

    const splitPill = (ic: typeof globeIcon, label: string, value: string) => (
      <Row
        radius={14}
        background={th.pSurface}
        borderWidth={1}
        borderColor={th.pBorder}
        align="center"
        padding={[0, 2]}
      >
        <Row padding={[5, 10]} gap={5} align="center">
          <Icon src={ic} size={13} color={th.pTextSoft} />
          <Text fontSize={13} color={th.pTextSoft}>{label}</Text>
        </Row>
        <Box width={1} height={14} background={th.pBorder} />
        <Row padding={[5, 9]} gap={4} align="center">
          <Text fontSize={12.5} color={th.pMuted}>{value}</Text>
          <Icon src={chevDnIcon} size={11} color={th.pMuted} />
        </Row>
      </Row>
    )

    const isDict = sn.dict === "listening" || sn.dict === "writing"
    const lvls = isDict ? levels(sn.tick) : []

    const answerGlyph = sn.action === "translate" ? globeIcon : nibIcon
    const answerTitle =
      sn.action === "translate"
        ? sn.status === "running" ? "Translating to Spanish…" : "Spanish translation"
        : sn.status === "running" ? "Fixing…" : "Fixed"

    return (
      <Column
        {...abs(px, py)}
        width={PANEL_W}
        radius={16}
        padding={14}
        gap={12}
        background={th.pBg}
        borderWidth={th.dark ? 0 : 1}
        borderColor={th.dark ? undefined : th.pBorder}
        shadow={th.panelShadows}
        opacity={o}
        y={-6 * (1 - inn)}
        scale={0.985 + 0.015 * inn}
        originY={0}
      >
        {/* Header */}
        <Row width="100%" align="center" gap={6}>
          <Icon src={nibIcon} size={15} color={th.pAccent} />
          <Text fontSize={13.5} fontWeight={600} color={th.pText}>Fettle</Text>
          <Spacer />
          {toolBtn(gearIcon)}
          {toolBtn(pinIcon)}
          {toolBtn(closeIcon)}
        </Row>

        {/* Source or live recorder */}
        {isDict ? (
          <Row
            width="100%"
            minHeight={56}
            padding={[6, 10]}
            gap={10}
            align="center"
            radius={10}
            background={th.pSurface}
            borderWidth={1}
            borderColor={th.pAccent}
          >
            <Row grow={1} align="center" gap={10}>
              <Row grow={1} height={22} align="center" justify="space-between">
                {lvls.map((lvl) => (
                  <Box width={2} height={Math.round(2 + lvl * 18)} radius={1} background={th.pAccent} />
                ))}
              </Row>
              <Text fontSize={12} color={th.pMuted} shrink={0}>
                {`${Math.floor(sn.secs / 60)}:${String(sn.secs % 60).padStart(2, "0")}`}
              </Text>
            </Row>
            {sn.dict === "listening" && !sn.stopping ? (
              <Row size={26} radius={7} background={th.pAccent} justify="center" align="center">
                <Icon src={micIcon} size={14} color={th.pAccentText} />
              </Row>
            ) : (
              <Row size={26} justify="center" align="center">
                <Spinner fontSize={12} color={th.pMuted} />
              </Row>
            )}
          </Row>
        ) : (
          <Row
            width="100%"
            align="start"
            radius={10}
            background={th.pSurface}
            borderWidth={1}
            borderColor={th.pBorder}
            padding={[8, 10]}
            gap={4}
          >
            <Box grow={1} minHeight={48} padding={[2, 4]}>
              <Text fontSize={13.5} lineHeight={1.45} color={sn.source ? th.pText : th.pMuted}>
                {sn.source || "Select text in any app and press the shortcut, or type here"}
              </Text>
            </Box>
            <Row gap={2} paddingTop={0} shrink={0}>
              {toolBtn(micIcon)}
              {sn.source ? toolBtn(closeIcon) : null}
            </Row>
          </Row>
        )}

        {/* Actions */}
        <Row width="100%" align="center" justify="center" gap={8}>
          <Row radius={14} padding={[5, 12]} gap={6} align="center" background={th.pAccent}>
            <Icon src={nibIcon} size={13} color={th.pAccentText} />
            <Text fontSize={13} fontWeight="medium" color={th.pAccentText}>Fix</Text>
          </Row>
          {splitPill(globeIcon, "Translate", "Spanish")}
          {splitPill(penIcon, "Rewrite", "Formal")}
        </Row>

        {/* Answer card */}
        {sn.answer ? (
          <Column
            width="100%"
            gap={10}
            padding={12}
            radius={12}
            background={th.pSurface}
            borderWidth={1}
            borderColor={th.pBorder}
          >
            <Row width="100%" height={26} align="center" gap={8}>
              <Icon src={answerGlyph} size={14} color={th.pAccent} />
              <Text fontSize={13} fontWeight={600} color={th.pText}>{answerTitle}</Text>
              {sn.status === "running" ? <Spinner fontSize={11} color={th.pMuted} /> : null}
              <Spacer />
              {sn.status === "running" ? (
                <Row padding={[3, 8]} gap={5} align="center">
                  <Icon src={stopIcon} size={12} color={th.pMuted} />
                  <Text fontSize={12.5} color={th.pMuted}>Stop</Text>
                </Row>
              ) : null}
              {sn.status === "done" && sn.changed ? (
                <Row align="center" gap={6}>
                  <Text fontSize={12} color={th.pMuted}>Show changes</Text>
                  <Row width={32} height={18} radius={9} padding={2} background={th.pAccent} justify="end" align="center">
                    <Box size={14} radius={7} background="#ffffff" shadow={{ y: 1, blur: 2, color: "rgba(0,0,0,0.25)" }} />
                  </Row>
                </Row>
              ) : null}
            </Row>

            <Box width="100%" height={1} background={th.pBorder} />

            {sn.status === "running" ? (
              sn.text.trim() === "" ? (
                <Text fontSize={13.5} color={th.pMuted}>Thinking…</Text>
              ) : (
                <Text fontSize={13.5} lineHeight={1.45} color={th.pText}>{sn.text}</Text>
              )
            ) : sn.action === "fix" && !sn.changed ? (
              <Text fontSize={12} color={th.pMuted}>Looks good. Nothing to fix.</Text>
            ) : sn.changed ? (
              <RichText fontSize={13.5} lineHeight={1.5} color={th.pText}>
                {MAIL_DIFF.map((p, idx) => {
                  const prev = idx > 0 ? MAIL_DIFF[idx - 1].kind : "same"
                  const gap = prev === "del" && p.kind === "add" ? <Text>{"\u2009"}</Text> : null
                  if (p.kind === "same") return <Text>{p.text}</Text>
                  if (p.kind === "del") {
                    return (
                      <Text color={th.delFg} background={th.delBg} strikethrough padding={[0, 2]} radius={3}>
                        {p.text}
                      </Text>
                    )
                  }
                  return [
                    gap,
                    <Text color={th.addFg} background={th.addBg} fontWeight="medium" padding={[0, 2]} radius={3}>
                      {p.text}
                    </Text>,
                  ]
                })}
              </RichText>
            ) : (
              <Text fontSize={13.5} lineHeight={1.45} color={th.pText}>{sn.text}</Text>
            )}

            {sn.status === "done" ? (
              <Row width="100%" gap={8} align="center">
                <Spacer />
                <Row
                  radius={14}
                  padding={[5, 12]}
                  gap={6}
                  align="center"
                  background={th.pBg}
                  borderWidth={1}
                  borderColor={th.pBorder}
                >
                  <Icon src={copyIcon} size={13} color={th.pText} />
                  <Text fontSize={13} color={th.pText}>Copy</Text>
                </Row>
                <Row radius={14} padding={[5, 12]} gap={6} align="center" background={th.pAccent}>
                  <Icon src={replaceIcon} size={13} color={th.pAccentText} />
                  <Text fontSize={13} fontWeight="medium" color={th.pAccentText}>Replace</Text>
                </Row>
              </Row>
            ) : null}
          </Column>
        ) : null}
      </Column>
    )
  }

  function speech() {
    if (t < T.listen || t >= T.landed + 0.5) return null
    const a = T.listen + 0.25, b = T.stop - 0.35
    const step = (b - a) / SPOKEN.length
    const n = Math.floor((t - a) / step)
    const o = Math.min(prog(t, T.listen, T.listen + 0.3), 1 - prog(t, T.landed, T.landed + 0.4))
    // Panel sits at y=70 with no answer card during dictation (~172px tall).
    const top = 70 + 178 + 18
    return (
      <Row {...abs(WIN_MID_X - 270, top)} width={540} justify="center" opacity={o}>
        <Row
          maxWidth={540}
          padding={[12, 16]}
          gap={10}
          align="start"
          radius={14}
          background={th.win}
          borderWidth={1}
          borderColor={th.winEdge}
          shadow={th.winShadow}
        >
          <Icon src={micIcon} size={16} marginTop={2} color={th.accent} shrink={0} />
          <RichText fontSize={15} lineHeight={1.45} italic>
            <Text color={th.faint}>“</Text>
            {SPOKEN.slice(0, Math.max(0, n + 1)).map((w, i) => (
              <Text color={w.filler ? th.faint : th.text}>{(i === 0 ? "" : " ") + w.word}</Text>
            ))}
            {n >= SPOKEN.length - 1 ? <Text color={th.faint}>”</Text> : null}
          </RichText>
        </Row>
      </Row>
    )
  }

  function pointer() {
    const { x, y, press } = pointerAt(t)
    const grow = 1 - press
    const squeeze = 1 - 0.12 * Math.sin(Math.min(1, (1 - press) * 3) * Math.PI) * on(press > 0)
    return [
      <Box
        {...abs(x - 18, y - 18)}
        size={36}
        radius={18}
        borderWidth={2}
        borderColor={alpha(th.accent, 0.7 * press)}
        background={alpha(th.accent, 0.14 * press)}
        scale={0.3 + 0.9 * grow}
      />,
      <Icon
        src={arrow}
        {...abs(x - 8.2, y - 4.6)}
        size={28}
        scale={squeeze}
        origin={[0.29, 0.16]}
      />,
    ]
  }

  function captionMotion(i: number) {
    const sp = spans[i]
    let inn = outCubic(prog(t, sp[0] + 0.05, sp[0] + 0.45))
    if (i === 0) {
      inn = t >= T.end - 0.5 ? outCubic(prog(t, T.end - 0.3, T.end)) : 1
    }
    const out = i === 0 && t >= T.end - 0.5 ? 0 : prog(t, sp[1] - 0.35, sp[1] - 0.05)
    return { opacity: Math.min(inn, 1 - out), y: 10 * (1 - inn) - 8 * out }
  }

  function progress(i: number, marginBottom: number) {
    const sp = spans[i]
    return (
      <Row gap={6} marginBottom={marginBottom}>
        {CAPTIONS.map((_, j) => {
          const p =
            j < i ? 1 : j === i && !(i === 0 && t >= T.end - 0.5) ? prog(t, sp[0], sp[1]) : 0
          return (
            <Box width={30} height={3} radius={2} background={th.line} overflow="clip">
              <Box height="100%" width={30 * p} background={th.accent} />
            </Box>
          )
        })}
      </Row>
    )
  }

  const keyPresses = [
    { at: T.selectAll - 0.1, keys: ["⌘", "A"] },
    { at: T.summon2 - 0.25, keys: ["⌃", "⌥", "E"] },
    { at: T.replace2 - 0.15, keys: ["⌘", "↩"] },
    { at: T.send2 - 0.15, keys: ["↩"] },
    { at: T.summon3 - 0.25, keys: ["⌃", "⌥", "E"] },
    { at: T.send3 - 0.15, keys: ["↩"] },
  ]

  function keys(x: number, y: number) {
    return keyPresses
      .filter((k) => t >= k.at && t < k.at + 0.8)
      .map((k) => {
        const inn = outCubic(prog(t, k.at, k.at + 0.18))
        const o = Math.min(inn, 1 - prog(t, k.at + 0.6, k.at + 0.8))
        return (
          <Row {...abs(x, y)} gap={8} opacity={o} y={8 * (1 - inn)} scale={0.94 + 0.06 * inn} originX={0}>
            {k.keys.map((key, i) => {
              const at = k.at + 0.08 * i
              const p = Math.exp(-Math.max(0, t - at) * 10) * on(t >= at)
              return (
                <Row
                  minWidth={46}
                  height={46}
                  padding={[0, 12]}
                  justify="center"
                  align="center"
                  radius={10}
                  background={th.keyBg}
                  borderWidth={[1, 1, 3, 1]}
                  borderColor={th.keyEdge}
                  shadow={{ y: 6, blur: 18, color: "rgba(0,0,0,0.16)" }}
                  y={2 * p}
                >
                  <Text fontSize={19} fontWeight="medium" color={th.keyText}>{key}</Text>
                </Row>
              )
            })}
          </Row>
        )
      })
  }

  const sceneContent = () => [mail(), chat(), fettlePanel(), speech(), pointer()]

  if (!mobile) {
    return (
      <Box width="100%" height="100%" background={th.bg}>
        {CAPTIONS.map((c, i) => (
          <Column {...abs(56, 0)} width={276} height={STAGE_H} justify="center" {...captionMotion(i)}>
            {progress(i, 22)}
            <Text fontSize={34} fontWeight={750} letterSpacing={-1} lineHeight={1.08} color={th.text}>{c.title1}</Text>
            <Text fontSize={34} fontWeight={750} letterSpacing={-1} lineHeight={1.08} color={th.text}>{c.title2}</Text>
            <Text marginTop={16} fontSize={15} lineHeight={1.5} color={th.muted}>{c.body}</Text>
            <Box width="100%" height={1} background={th.line} marginTop={20} marginBottom={12} />
            <Text fontSize={12.5} lineHeight={1.45} color={th.faint}>{c.note}</Text>
          </Column>
        ))}
        {sceneContent()}
        {keys(56, 478)}
      </Box>
    )
  }

  // Mobile cut: caption above, camera moving over the desktop stage to keep
  // the panel filling the width while it is open.
  const wide = (VIEW_W - 24) / WIN_W
  const wx = WIN_MID_X, wy = WIN_Y + WIN_H / 2
  let zoom = 0, zoomScene = 0
  for (let i = 0; i < PANEL_SPANS.length; i++) {
    const sp = PANEL_SPANS[i]
    const z = Math.min(
      inOutCubic(prog(t, sp[0] - 0.1, sp[0] + 0.5)),
      1 - inOutCubic(prog(t, sp[1] + 0.1, sp[1] + 0.7))
    )
    if (z > zoom) {
      zoom = z
      zoomScene = i
    }
  }
  const [px, py] = panelAt(zoomScene)
  const scale = lerp(wide, 1, zoom)
  const cx = lerp(wx, px + PANEL_W / 2, zoom)
  const cy = lerp(wy, py - 28 + VIEW_H / 2, zoom)

  return (
    <Box width="100%" height="100%" background={th.bg}>
      {CAPTIONS.map((c, i) => (
        <Column {...abs(28, 0)} width={MOBILE_W - 56} height={CAPTION_H} justify="center" {...captionMotion(i)}>
          {progress(i, 16)}
          <Text fontSize={30} fontWeight={750} letterSpacing={-0.8} lineHeight={1.1} color={th.text}>
            {c.title1 + " " + c.title2}
          </Text>
          <Text marginTop={10} fontSize={16} lineHeight={1.45} color={th.muted}>{c.body}</Text>
        </Column>
      ))}
      <Box {...abs(0, CAPTION_H)} width={VIEW_W} height={VIEW_H} overflow="clip">
        <Box
          {...abs(0, 0)}
          width={STAGE_W}
          height={STAGE_H}
          x={VIEW_W / 2 - cx * scale}
          y={VIEW_H / 2 - cy * scale}
          scale={scale}
          origin={[0, 0]}
        >
          {sceneContent()}
        </Box>
      </Box>
      {keys(28, MOBILE_H - 28 - 46)}
    </Box>
  )
}

function video(dark: boolean, mobile: boolean) {
  const th = themeFor(dark)
  return defineVideo({
    width: (mobile ? MOBILE_W : STAGE_W) * 2,
    height: (mobile ? MOBILE_H : STAGE_H) * 2,
    scale: 2,
    fps: FPS,
    duration: Math.round(T.end * FPS),
    background: th.bg,
    dark,
    motionBlur: 6,
    render: (frame) => demo(th, frame.exact / FPS, mobile),
  })
}

export const light = video(false, false)
export const dark = video(true, false)
export const lightMobile = video(false, true)
export const darkMobile = video(true, true)
export default light
