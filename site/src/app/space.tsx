"use client";

import { useEffect, useRef } from "react";
import { Land } from "./space-land";

// The hero background: a night sky.
//   - black sky with a canvas starfield that twinkles and drifts very slowly
//   - shooting stars that streak across every few seconds
//   - a little neutral light on the horizon
//   - the landscape from space-land.tsx on top (the stars simply stop where
//     the land begins)
// It stops drawing when it is off screen or the tab is hidden, and with
// "reduce motion" it paints one still frame with no shooting stars.

const STAR_COLORS = ["255,255,255", "255,255,255", "255,255,255", "255,244,226", "255,236,210"];

type Star = { x: number; y: number; z: number; r: number; tw: number; ph: number; c: string };
type Streak = { x: number; y: number; vx: number; vy: number; len: number; age: number; dur: number };

function Stars({ lite = false }: { lite?: boolean }) {
  const ref = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const canvas = ref.current;
    const ctx = canvas?.getContext("2d");
    if (!canvas || !ctx) return;

    const still = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    // shortcut: "lite" (fixed background on phones) halves the stars, drops shooting stars and draws at 1x; upgrade if phones should match desktop.
    const small = lite && window.matchMedia("(max-width: 639px)").matches;
    const dpr = small ? 1 : Math.min(window.devicePixelRatio || 1, 2);
    let w = 0;
    let h = 0;
    let stars: Star[] = [];
    const streaks: Streak[] = [];
    let nextStreak = 1200;
    let visible = true;
    let raf = 0;
    let last = 0;

    const build = () => {
      const r = canvas.getBoundingClientRect();
      w = r.width;
      h = r.height;
      canvas.width = Math.round(w * dpr);
      canvas.height = Math.round(h * dpr);
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      const n = Math.max(small ? 60 : 120, Math.round((w * h) / (small ? 9000 : 4200)));
      stars = Array.from({ length: n }, () => {
        const z = Math.random();
        return {
          x: Math.random() * w,
          y: Math.random() * h * 0.94,
          z,
          r: 0.3 + z * 1.0 + (Math.random() < 0.035 ? 0.8 : 0),
          tw: 0.25 + Math.random() * 0.9,
          ph: Math.random() * Math.PI * 2,
          c: STAR_COLORS[Math.floor(Math.random() * STAR_COLORS.length)],
        };
      });
    };

    const spawn = () => {
      const speed = 0.75 + Math.random() * 0.7; // pixels per millisecond
      const angle = ((16 + Math.random() * 22) * Math.PI) / 180;
      streaks.push({
        x: w * (0.25 + Math.random() * 0.85),
        y: Math.random() * h * 0.32,
        vx: -Math.cos(angle) * speed,
        vy: Math.sin(angle) * speed,
        len: 110 + Math.random() * 130,
        age: 0,
        dur: 850 + Math.random() * 700,
      });
    };

    const draw = (t: number, dt: number) => {
      ctx.clearRect(0, 0, w, h);

      for (const s of stars) {
        if (!still) {
          s.x -= (0.0007 + s.z * 0.0035) * dt;
          if (s.x < -2) s.x = w + 2;
        }
        const flick = still ? 0.8 : 0.5 + 0.5 * Math.sin(t * 0.001 * s.tw + s.ph);
        const a = (0.2 + 0.8 * s.z) * (0.45 + 0.55 * flick);
        ctx.fillStyle = `rgba(${s.c},${a.toFixed(3)})`;
        ctx.beginPath();
        ctx.arc(s.x, s.y, s.r, 0, Math.PI * 2);
        ctx.fill();
        if (s.r > 1.2) {
          ctx.fillStyle = `rgba(${s.c},${(a * 0.16).toFixed(3)})`;
          ctx.beginPath();
          ctx.arc(s.x, s.y, s.r * 3.4, 0, Math.PI * 2);
          ctx.fill();
        }
      }

      if (still) return;

      nextStreak -= dt;
      if (!small && nextStreak <= 0 && streaks.length < 3) {
        spawn();
        nextStreak = 1400 + Math.random() * 3200;
      }
      for (let i = streaks.length - 1; i >= 0; i--) {
        const s = streaks[i];
        s.age += dt;
        s.x += s.vx * dt;
        s.y += s.vy * dt;
        const p = s.age / s.dur;
        if (p >= 1 || s.x < -60 || s.y > h * 0.9) {
          streaks.splice(i, 1);
          continue;
        }
        const fade = Math.sin(Math.PI * Math.min(1, p)); // in, then out
        const mag = Math.hypot(s.vx, s.vy);
        const tx = s.x - (s.vx / mag) * s.len;
        const ty = s.y - (s.vy / mag) * s.len;
        const g = ctx.createLinearGradient(tx, ty, s.x, s.y);
        g.addColorStop(0, "rgba(255,255,255,0)");
        g.addColorStop(1, `rgba(255,255,255,${(0.95 * fade).toFixed(3)})`);
        ctx.strokeStyle = g;
        ctx.lineWidth = 1.7;
        ctx.lineCap = "round";
        ctx.beginPath();
        ctx.moveTo(tx, ty);
        ctx.lineTo(s.x, s.y);
        ctx.stroke();
        ctx.fillStyle = `rgba(255,255,255,${(0.9 * fade).toFixed(3)})`;
        ctx.beginPath();
        ctx.arc(s.x, s.y, 1.7, 0, Math.PI * 2);
        ctx.fill();
        ctx.fillStyle = `rgba(255,255,255,${(0.16 * fade).toFixed(3)})`;
        ctx.beginPath();
        ctx.arc(s.x, s.y, 6, 0, Math.PI * 2);
        ctx.fill();
      }
    };

    const frame = (t: number) => {
      const dt = Math.min(48, last ? t - last : 16);
      last = t;
      draw(t, dt);
      raf = window.requestAnimationFrame(frame);
    };
    const start = () => {
      if (still || raf || !visible || document.hidden) return;
      last = 0;
      raf = window.requestAnimationFrame(frame);
    };
    const stop = () => {
      window.cancelAnimationFrame(raf);
      raf = 0;
    };

    const onVisibility = () => (document.hidden ? stop() : start());
    const io = new IntersectionObserver(([entry]) => {
      visible = entry.isIntersecting;
      if (visible) start();
      else stop();
    });
    const ro = new ResizeObserver(() => {
      build();
      draw(performance.now(), 16);
    });

    build();
    draw(performance.now(), 16);
    io.observe(canvas);
    ro.observe(canvas);
    document.addEventListener("visibilitychange", onVisibility);
    start();

    return () => {
      stop();
      io.disconnect();
      ro.disconnect();
      document.removeEventListener("visibilitychange", onVisibility);
    };
  }, [lite]);;

  return <canvas ref={ref} aria-hidden="true" className="absolute inset-0 h-full w-full" />;
}

// fixed: the sky behind the whole home page. The page wraps it in a sticky,
// viewport-tall box (page.tsx), so it fills that box; the attribute switches
// on the see-through section styles in globals.css.
export function Space({ fixed = false }: { fixed?: boolean }) {
  return (
    <div
      aria-hidden="true"
      data-fixed-bg={fixed ? "" : undefined}
      className={`pointer-events-none inset-0 overflow-hidden absolute`}
      style={{ background: "linear-gradient(to bottom, #000 0%, #000 50%, #08090a 82%, #0e0f11 100%)" }}
    >
      <Stars lite={fixed} />

      {/* A little light on the horizon, in layers. It is kept low: the land is
          what separates the layers, not the glow. (The land is drawn on top, so only
          the gaps between peaks show it.) */}
      <div
        className="absolute inset-x-0 bottom-0 h-[36%]"
        style={{
          background:
            "linear-gradient(to top, rgb(255 255 255 / 0.07) 0%, rgb(255 255 255 / 0.03) 30%, transparent 100%)",
        }}
      />
      <div
        className="absolute inset-x-0 bottom-0 h-[40%]"
        style={{ background: "radial-gradient(50% 80% at 50% 100%, rgb(255 246 230 / 0.10), transparent 72%)" }}
      />
      <Land />
    </div>
  );
}
