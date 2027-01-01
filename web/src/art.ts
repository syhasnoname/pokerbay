// Pixel art shared with the offline study in docs/pokerbay.html.
type Rect = (x: number, y: number, w: number, h: number, color: string) => void
type Draw = (g: CanvasRenderingContext2D, r: Rect) => void
function bitmap(w: number, h: number, draw: Draw) {
  const c = Object.assign(document.createElement("canvas"), { width: w, height: h })
  const g = c.getContext("2d")
  if (g) {
    g.imageSmoothingEnabled = false
    draw(g, (x, y, a, b, col) => {
      g.fillStyle = col
      g.fillRect(x, y, a, b)
    })
  }
  return c
}
const ink = "#15172a",
  white = "#fffef4"
// Original low-resolution artwork, drawn on integer coordinates.
export function portrait(i: number) {
  const [bg, fur, shadow, muzzle] = (
    [
      ["#96d3ed", "#ffae3e", "#e1732f", "#fff1d9"],
      ["#ffe881", "#eff6ff", "#9aafc8", "#fff"],
      ["#ffb1b4", "#56477e", "#302d4c", "#bea4dd"],
      ["#b0cf79", "#c87949", "#884731", "#f5ce8f"],
      ["#efab71", "#f8e6b2", "#c19b66", "#fff9e5"],
      ["#abb7ee", "#92d675", "#4a9956", "#e7ffae"],
      ["#e4a7d3", "#ffdcd2", "#df909d", "#fff6ec"],
      ["#93dfd3", "#c5cce4", "#6f819a", "#fff"],
      ["#fcdf94", "#ed7a46", "#b23e2a", "#fff1d2"],
      ["#7dbdeb", "#262344", "#15162c", "#fff9d6"],
    ] as const
  )[i]!
  return bitmap(24, 24, (g, r) => {
    r(0, 0, 24, 24, bg)
    const pair: Rect = (x, y, w, h, col) => {
      r(x, y, w, h, col)
      r(24 - x - w, y, w, h, col)
    }
    const band = (x: number, y: number, h: number, col: string) => r(x, y, 24 - 2 * x, h, col)
    band(5, 21, 3, ink)
    band(7, 22, 2, ["#3469c4", "#e54c32", "#519ebe", "#97bb1c"][i % 4]!)
    if (i === 1 || i === 6) {
      pair(5, 0, 5, 11, ink)
      pair(6, 1, 3, 9, fur)
      pair(7, 3, 2, 7, "#fb9795")
    } else if ([0, 2, 4, 8].includes(i)) {
      for (let j = 0; j < 8; j++) {
        pair(3, 2 + j, 2 + Math.min(5, j), 1, ink)
        if (j > 0) pair(4, 2 + j, Math.min(5, j), 1, fur)
      }
      pair(5, 6, 2, 3, "#ef876a")
    } else if (i !== 9) {
      pair(3, 4, 7, 6, ink)
      pair(4, 3, 5, 8, ink)
      pair(4, 5, 5, 5, fur)
      pair(5, 4, 3, 5, fur)
      if (i === 5) {
        pair(5, 5, 3, 3, white)
        pair(6, 5, 2, 2, ink)
      } else pair(5, 5, 3, 3, shadow)
    }
    band(8, 6, 16, ink)
    band(5, 7, 14, ink)
    band(3, 9, 10, ink)
    band(2, 11, 6, ink)
    band(8, 7, 14, fur)
    band(5, 8, 12, fur)
    band(4, 9, 9, fur)
    band(3, 11, 6, fur)
    band(6, 19, 1, shadow)
    band(8, 20, 1, shadow)
    pair(4, 16, 1, 2, shadow)
    if (i === 0 || i === 2 || i === 7) {
      pair(8, 7, 2, 3, shadow)
      band(11, 7, 4, shadow)
      pair(3, 12, 2, 1, shadow)
    }
    if (i === 4 || i === 9 || i === 8) {
      pair(5, 12, 6, 6, muzzle)
      band(8, 14, 4, muzzle)
    }
    if (i === 7) pair(5, 11, 5, 5, shadow)
    if (i !== 5) {
      pair(7, 12, 2, 3, ink)
      pair(7, 12, 1, 1, white)
    }
    band(9, 15, 5, muzzle)
    band(7, 16, 3, muzzle)
    pair(5, 15, 3, 1, "#ff8a84")
    band(11, 15, 1, ink)
    pair(10, 16, 1, 1, ink)
    if (i === 9) {
      band(9, 15, 2, "#ffae19")
      band(10, 17, 1, "#ef671d")
    }
    if (i === 5) {
      band(8, 15, 1, ink)
      pair(7, 14, 1, 1, ink)
    }
    if (i === 3 || i === 9) {
      band(7, 1, 6, ink)
      band(8, 2, 4, "#ed4447")
      band(5, 4, 3, ink)
      band(6, 4, 2, "#f14036")
      r(12, 6, 10, 2, ink)
      r(10, 3, 3, 2, white)
    }
    if (i === 2 || i === 6) {
      pair(4, 2, 3, 4, "#ce113d")
      r(5, 4, 6, 1, "#f93965")
      r(7, 3, 2, 3, "#ffde4f")
    }
  })
}
const suits = "♠♥♦♣"
const shapes = [
  "0001000/0011100/0111110/1111111/1111111/0101010/0011100",
  "0110110/1111111/1111111/0111110/0011100/0001000",
  "0001000/0011100/0111110/1111111/0111110/0011100/0001000",
  "0011100/0011100/0001000/1101011/1111111/1101011/0011100",
]
function stamp(r: Rect, pattern: string, x: number, y: number, size: number, color: string) {
  pattern.split("/").forEach((row, j) =>
    [...row].forEach((n, i) => {
      if (n === "1") r(x + i * size, y + j * size, size, size, color)
    }),
  )
}
export function card(value?: string) {
  const c = bitmap(46, 64, (g, r) => {
    r(0, 0, 46, 64, "#152721")
    r(1, 1, 44, 62, "#fffef6")
    if (!value) {
      r(3, 3, 40, 58, "#113279")
      for (let y = 5; y < 60; y += 4)
        for (let x = 5; x < 41; x += 4) r(x, y, 3, 3, (x + y) % 8 === 2 ? "#4b83c7" : "#9ed5f1")
      r(10, 19, 26, 26, "#113279")
      r(11, 20, 24, 24, "#548ee1")
      r(13, 22, 20, 20, "#102c79")
      stamp(r, shapes[0]!, 16, 25, 2, white)
      return
    }
    const suit = suits.indexOf(value[1]!),
      color = suit === 1 || suit === 2 ? "#d22132" : "#151725"
    for (let j = 0; j < 2; j++) {
      g.fillStyle = color
      g.font = "bold 18px Arial"
      g.fillText(value[0] === "T" ? "10" : value[0]!, 4, 18, 17)
      stamp(r, shapes[suit]!, 6, 20, 1, color)
      g.translate(46, 64)
      g.rotate(Math.PI)
    }
    stamp(r, shapes[suit]!, 16, 25, 2, color)
  })
  c.className = "card"
  c.role = "img"
  c.ariaLabel = value ? value.replace("T", "10") : "背面"
  if (!c.getContext("2d"))
    return Object.assign(document.createElement("span"), { className: "card", textContent: c.ariaLabel })
  return c
}
export function chips(single = false) {
  return bitmap(single ? 30 : 62, 30, (g, r) => {
    function chip(x: number, y: number, a: string, b: string) {
      r(x + 4, y, 12, 11, ink)
      r(x + 1, y + 1, 18, 9, ink)
      r(x, y + 3, 20, 5, ink)
      r(x + 2, y + 2, 16, 7, b)
      r(x + 1, y + 3, 18, 5, b)
      r(x + 2, y + 2, 16, 4, a)
      r(x + 4, y + 1, 12, 6, a)
      for (const p of [3, 8, 15]) r(x + p, y + 6, 3, 3, white)
      r(x + 6, y + 2, 8, 4, white)
      r(x + 7, y + 3, 6, 2, a)
      r(x + 2, y + 3, 3, 2, white)
      r(x + 15, y + 3, 3, 2, white)
    }
    function pile(x: number, y: number, n: number, a: string, b: string) {
      for (let i = 0; i < n; i++) chip(x, y - i * 4, a, b)
    }
    if (!single) {
      pile(0, 16, 3, "#4291ff", "#19429c")
      pile(17, 14, 4, "#ffc526", "#ba6000")
      pile(42, 16, 2, "#d9d7bf", "#777472")
    }
    pile(single ? 5 : 29, 19, 3, "#f44534", "#9e122b")
  })
}
export const brand = () =>
  bitmap(123, 10, (g, r) => {
    const letters = [
      "11110/10001/10001/11110/10000/10000/10000",
      "01110/10001/10001/10001/10001/10001/01110",
      "10001/10010/10100/11000/10100/10010/10001",
      "11111/10000/10000/11110/10000/10000/11111",
      "11110/10001/10001/11110/10100/10010/10001",
      "11110/10001/10001/11110/10001/10001/11110",
      "01110/10001/10001/11111/10001/10001/10001",
      "10001/10001/01010/00100/00100/00100/00100",
    ]
    letters.forEach((l, i) => stamp(r, l, 31 + i * 8, 1, 1, "#b2deb4"))
    for (const x of [0, 97]) {
      r(x, 4, 25, 1, "#b2deb4")
      stamp(r, shapes[2]!, x + 9, 1, 1, "#b2deb4")
    }
  })
export function felt(c: HTMLCanvasElement, w: number, h: number, vertical: boolean) {
  c.width = Math.round(w / 2)
  c.height = Math.round(h / 2)
  const g = c.getContext("2d")
  if (!g) return
  const X = c.width / 2,
    Y = c.height / 2,
    R = X * (vertical ? 0.87 : 0.84),
    S = Y * (vertical ? 0.82 : 0.84)
  const rim = Math.max(7, Math.round(Math.min(R, S) * 0.131))
  const oval = (dy: number, pad: number, color: string) => {
    g.fillStyle = color
    for (let j = -Math.floor(S - pad); j <= S - pad; j++) {
      const dx = Math.round((R - pad) * Math.sqrt(1 - (j / (S - pad)) ** 2))
      g.fillRect(Math.round(X) - dx, Math.round(Y) + dy + j, dx * 2, 1)
    }
  }
  oval(7, -2, "#005353")
  oval(5, -2, "#122526")
  oval(4, -1, "#401e1a")
  oval(2, -1, "#673a23")
  oval(0, -2, "#241815")
  oval(0, -1, "#73381d")
  oval(0, 0, "#ffce7e")
  oval(0, 1, "#d68a49")
  oval(0, 2, "#985228")
  oval(0, Math.ceil(rim * 0.52), "#803918")
  oval(0, rim - 3, "#d2823e")
  oval(0, rim - 2, "#ffcd77")
  oval(0, rim - 1, "#492618")
  oval(0, rim, "#082d24")
  oval(1, rim + 1, "#084634")
  oval(2, rim + 2, "#095d40")
  oval(2, rim + 4, "#0b724d")
  let seed = 67
  const random = () => (seed = (seed * 16807) % 2147483647) / 2147483647
  for (let i = 0; i < X * Y * 0.72; i++) {
    const t = random() * 2 * Math.PI,
      k = Math.sqrt(random())
    g.fillStyle = i % 2 ? "#033a3520" : "#78e68918"
    g.fillRect(
      Math.floor(X + Math.cos(t) * (R - rim - 4) * k),
      Math.floor(Y + Math.sin(t) * (S - rim - 5) * k + 2),
      1,
      1,
    )
  }
  for (let i = 0; i < 48; i++) {
    const a = (Math.PI * i) / 24
    const x = Math.round(X + (R - rim * 0.5) * Math.cos(a)),
      y = Math.round(Y + (S - rim * 0.5) * Math.sin(a))
    g.fillStyle = "#432618"
    g.fillRect(x - 1, y, 3, 3)
    g.fillStyle = "#ffcd69"
    g.fillRect(x - 1, y - 1, 3, 3)
    g.fillStyle = white
    g.fillRect(x - 1, y - 1, 1, 1)
  }
  g.strokeStyle = "#96cd9077"
  g.lineWidth = 1
  g.setLineDash([3, 3])
  g.beginPath()
  g.ellipse(X, Y + 1, R - rim * 1.7, S - rim * 1.7, 0, 0, Math.PI * 2)
  g.stroke()
}
