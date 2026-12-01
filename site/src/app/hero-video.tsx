"use client";

import { useEffect, useRef, useState } from "react";

// The hero demo video. Drop the file at site/public/hero.mp4 (and, if you
// have one, a still frame at site/public/hero-poster.jpg) and it plays here.
// `available` comes from the page, which checks whether hero.mp4 exists.
// Until it does, a finished-looking frame holds the space (no "goes here" box).
//
// It is a silent product loop: it autoplays muted and loops, with a pause
// button (moving content that lasts more than 5 seconds needs one) and no
// sound control, since the file has no sound. With "reduce motion" on, it
// does not autoplay.
export function HeroVideo({ available, poster }: { available: boolean; poster?: string }) {
  const video = useRef<HTMLVideoElement>(null);
  const [playing, setPlaying] = useState(false);

  useEffect(() => {
    const v = video.current;
    if (!v) return;
    if (window.matchMedia("(prefers-reduced-motion: reduce)").matches) {
      v.pause();
      return;
    }
    v.play().catch(() => {});
  }, []);

  if (!available) {
    return (
      <div className="relative flex aspect-video w-full flex-col items-center justify-center gap-5 overflow-hidden rounded-2xl border border-border bg-code-bg px-6 text-center shadow-2xl shadow-black/60">
        {/* a faint lime horizon and grid, so the frame reads as a screen, not a gap */}
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-0 bg-[radial-gradient(ellipse_at_50%_120%,rgb(212_255_58/0.14),transparent_60%)]"
        />
        <div
          aria-hidden="true"
          className="pointer-events-none absolute inset-0 opacity-40 [background-image:linear-gradient(rgb(255_255_255/0.04)_1px,transparent_1px),linear-gradient(90deg,rgb(255_255_255/0.04)_1px,transparent_1px)] [background-size:32px_32px] [mask-image:radial-gradient(ellipse_at_center,black,transparent_75%)]"
        />
        <span aria-hidden="true" className="relative flex h-14 w-14 items-center justify-center rounded-full border border-lime/40 bg-lime/10 text-lime">
          <svg viewBox="0 0 24 24" className="ml-0.5 h-6 w-6" fill="currentColor">
            <path d="M8 5v14l11-7z" />
          </svg>
        </span>
        <div className="relative">
          <p className="font-display text-xl font-bold tracking-[-0.01em] text-text sm:text-2xl">Demo video coming soon</p>
          <p className="mt-2 text-sm text-muted">
            Until then,{" "}
            <a href="/docs/getting-started/quickstart" className="text-accent underline underline-offset-4">
              try the Quickstart
            </a>
            .
          </p>
        </div>
      </div>
    );
  }

  return (
    <div className="group relative overflow-hidden rounded-2xl border border-border bg-code-bg shadow-2xl shadow-black/60">
      <video
        ref={video}
        className="aspect-video w-full object-cover"
        poster={poster}
        muted
        loop
        playsInline
        preload="metadata"
        onPlay={() => setPlaying(true)}
        onPause={() => setPlaying(false)}
      >
        <source src="/hero.mp4" type="video/mp4" />
        <p className="p-6 text-sm text-muted">
          Your browser can&apos;t play this video.{" "}
          <a href="/hero.mp4" download className="text-accent underline underline-offset-4">
            Download it
          </a>{" "}
          or{" "}
          <a href="/docs/getting-started/quickstart" className="text-accent underline underline-offset-4">
            read the Quickstart
          </a>
          .
        </p>
      </video>

      <div className="absolute bottom-3 right-3 flex gap-2">
        <button
          type="button"
          onClick={() => {
            const v = video.current;
            if (!v) return;
            if (v.paused) v.play().catch(() => {});
            else v.pause();
          }}
          aria-label={playing ? "Pause video" : "Play video"}
          className="flex h-10 w-10 cursor-pointer items-center justify-center rounded-full border border-white/20 bg-black/60 text-white backdrop-blur-sm transition-colors hover:bg-black/80"
        >
          <svg aria-hidden="true" viewBox="0 0 24 24" className="h-4 w-4" fill="currentColor">
            {playing ? <path d="M6 5h4v14H6zM14 5h4v14h-4z" /> : <path d="M8 5v14l11-7z" />}
          </svg>
        </button>
      </div>
    </div>
  );
}
