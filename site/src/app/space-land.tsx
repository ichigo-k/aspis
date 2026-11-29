// The landscape under the night sky: layered mountain ranges that get lighter
// and hazier with distance, a rolling hill with two houses, and ragged firs in
// three depth layers. All in dark greys, so it reads as night. Far things are
// the lightest, the foreground the darkest, which is what separates the layers.
//
// The drawing is anchored to the right edge, so the houses and firs stay in
// view on narrow screens (the left side is cropped instead).

// Small seeded random numbers, so the trees come out the same on the server
// and in the browser (no flicker, no hydration mismatch).
function rng(seed: number) {
  let a = seed | 0;
  return () => {
    a = (a + 0x6d2b79f5) | 0;
    let t = Math.imul(a ^ (a >>> 15), 1 | a);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

// A fir tree outline as an SVG path: a tall narrow spire, many tiers of ragged
// branches that droop at the tips and differ left to right, and a thin trunk
// that leans a little.
function fir(cx: number, base: number, h: number, seed: number, lean = 0) {
  const r = rng(seed);
  const tiers = Math.max(8, Math.round(h / 8.5));
  const half = h * (0.14 + r() * 0.05);
  const top = base - h;
  const bodyBottom = base - h * 0.05;
  const step = (bodyBottom - top) / tiers;
  const trunk = Math.max(1.4, h * 0.02);

  const side = (dir: 1 | -1) => {
    const pts: [number, number][] = [];
    for (let i = 1; i <= tiers; i++) {
      const f = i / tiers;
      const y = top + step * i;
      const x0 = cx + lean * f * h;
      const w = half * Math.pow(f, 0.8) * (0.7 + 0.55 * r());
      pts.push([x0 + dir * w * (0.6 + 0.14 * r()), y + step * (0.04 + 0.14 * r())]); // twig, upper edge
      pts.push([x0 + dir * w, y + step * (0.26 + 0.28 * r())]); // drooping tip
      pts.push([x0 + dir * w * (0.24 + 0.2 * r()), y + step * (0.8 + 0.14 * r())]); // notch back in
    }
    return pts;
  };
  const xb = cx + lean * h;
  const pts: [number, number][] = [
    [cx, top],
    ...side(1),
    [xb + trunk, bodyBottom],
    [xb + trunk, base],
    [xb - trunk, base],
    [xb - trunk, bodyBottom],
    ...side(-1).reverse(),
  ];
  return "M" + pts.map((p) => `${p[0].toFixed(1)} ${p[1].toFixed(1)}`).join("L") + "Z";
}

// [x, base y, height] for each tree. Seeds are the index, so every tree differs.
const BACK_FIRS: [number, number, number][] = [
  [1010, 452, 150], [1062, 456, 195], [1110, 460, 150], [1152, 466, 215], [1198, 468, 170],
  [1252, 470, 205], [1300, 472, 160], [1346, 470, 225], [1396, 470, 195], [1436, 475, 235],
];
const MID_FIRS: [number, number, number][] = [
  [1086, 490, 175], [1176, 495, 235], [1236, 495, 190], [1326, 498, 255], [1386, 500, 215], [1432, 500, 275],
];
const FRONT_FIRS: [number, number, number][] = [
  [1160, 520, 255], [1372, 520, 325], [1430, 520, 355],
];

const LEFT_FIRS: [number, number, number][] = [
  [-720, 480, 150], [-668, 484, 205], [-612, 486, 160], [-300, 478, 130], [-248, 480, 95],
];

const trees = (list: [number, number, number][], seed0: number) =>
  list.map(([x, y, h], i) => <path key={i} d={fir(x, y, h, seed0 + i * 17, ((i % 3) - 1) * 0.012)} />);

export function Land() {
  return (
    <svg
      viewBox="-760 150 2200 345"
      preserveAspectRatio="xMaxYMax slice"
      aria-hidden="true"
      className="absolute inset-x-0 bottom-0 h-[35svh] min-h-[220px] w-full"
    >
      <defs>
        <linearGradient id="haze" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="#3b3f46" />
          <stop offset="1" stopColor="#202327" />
        </linearGradient>
        <linearGradient id="mist" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0" stopColor="#fff" stopOpacity="0" />
          <stop offset="0.5" stopColor="#fff" stopOpacity="0.07" />
          <stop offset="1" stopColor="#fff" stopOpacity="0" />
        </linearGradient>
      </defs>

      {/* far range: small jagged peaks, the lightest and hazy */}
      <path
        fill="url(#haze)"
        d="M-760 520V310L-700 290L-640 320L-570 275L-500 305L-420 255L-350 300L-280 268L-210 310L-140 280L-70 318L0 330L60 300L120 318L190 270L250 300L330 250L400 292L470 262L540 305L620 280L700 322L780 290L860 262L930 300L1000 270L1070 305L1150 255L1230 295L1310 268L1380 300L1440 280V520Z"
      />

      {/* a second faceted mountain further left, so wide screens are filled */}
      <path fill="#26292e" d="M-780 520V400L-680 330L-560 270L-470 225L-400 262L-330 300L-260 340L-180 390L-100 430L0 470V520Z" />
      <path fill="#3d4148" d="M-780 400L-680 330L-560 270L-470 225L-455 290L-520 350L-600 410L-700 450L-780 470Z" />
      <path fill="#32353b" d="M-455 290L-470 225L-400 262L-380 320L-420 360Z" />
      <path fill="#1b1d21" d="M-400 262L-330 300L-300 345L-360 330Z" />

      {/* the big faceted mountain, left: shadow side, then the lit planes.
          Moved down 62 so its peak is never cut off by the top of the box. */}
      <g transform="translate(0 62)">
        <path fill="#26292e" d="M-260 520L-120 450L-20 340L100 260L215 190L330 108L400 150L440 140L520 215L600 285L700 365L760 420V520Z" />
        <path fill="#3d4148" d="M-20 340L100 260L215 190L330 108L345 190L300 250L250 330L170 395L60 450L-190 510Z" />
        <path fill="#32353b" d="M345 190L330 108L400 150L430 210L400 280L350 330L300 250Z" />
        <path fill="#1b1d21" d="M400 150L440 140L520 215L470 290L430 210Z" />
      </g>

      {/* the second range, middle: three peaks, lit on their left faces */}
      <path fill="#2d3035" d="M700 520V400L760 330L820 262L880 305L930 240L965 205L1010 250L1060 280L1110 330L1170 380V520Z" />
      <path fill="#42464d" d="M820 262L880 305L860 380L800 420L760 330Z" />
      <path fill="#3a3e44" d="M965 205L1010 250L990 330L930 240Z" />
      <path fill="#2d3035" d="M1180 520V330L1250 270L1310 215L1370 262L1440 230V520Z" />
      <path fill="#40444b" d="M1250 270L1310 215L1325 290L1280 350L1220 360Z" />

      {/* mist drifting between the ranges */}
      <rect x="-780" y="300" width="2240" height="170" fill="url(#mist)" />


      {/* firs behind the houses, the lightest of the trees */}
      <g fill="#202328">{trees(BACK_FIRS, 100)}</g>

      {/* the ground: one continuous rolling hill across the whole width, with the two houses */}
      <path
        d="M-780 520V482C-560 464 -300 472 -60 478C150 484 380 472 560 478C700 452 860 462 1000 474S1300 486 1440 462V520Z"
        fill="#141619"
        stroke="#34383e"
        strokeWidth="1.1"
      />
      <g fill="#08090a">
        {/* the cottage */}
        <rect x="884" y="432" width="70" height="52" />
        <polygon points="872,436 919,398 966,436" />
        <rect x="942" y="402" width="10" height="24" />
        <rect x="954" y="456" width="26" height="28" />
        <polygon points="950,458 967,446 984,458" />
        {/* the house */}
        <rect x="1236" y="420" width="88" height="64" />
        <polygon points="1222,424 1280,372 1338,424" />
        <rect x="1306" y="376" width="12" height="26" />
        <rect x="1318" y="452" width="34" height="32" />
        <polygon points="1314,454 1335,438 1356,454" />
      </g>

      {/* a few firs on the left of the ground */}
      <g fill="#14161a">{trees(LEFT_FIRS, 700)}</g>

      {/* firs in front of the houses, getting darker as they get closer */}
      <g fill="#14161a">{trees(MID_FIRS, 300)}</g>
      <g fill="#08090a">{trees(FRONT_FIRS, 500)}</g>
    </svg>
  );
}
