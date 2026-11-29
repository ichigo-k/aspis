"use client";

import { useEffect, useRef, useState } from "react";

// The hero demo video. Drop the file at site/public/hero.mp4 (and, if you
// have one, a still frame at site/public/hero-poster.jpg) and it plays here.
// `available` comes from the page, which checks whether hero.mp4 exists.
//
// It autoplays muted and loops, like a product loop, but has a pause button
// (moving content that lasts more than 5 seconds needs one) and a sound
// button. With "reduce motion" on, it does not autoplay.
export function HeroVideo({ available, poster }: { available: boolean; poster?: string }) {
  const video = useRef<HTMLVideoElement>(null);
  const [playing, setPlaying] = useState(false);
  const [muted, setMuted] = useState(true);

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
      <div
        role="img"
        aria-label="The demo video will appear here"
        className="relative flex aspect-video w-full flex-col items-center justify-center gap-4 overflow-hidden rounded-2xl border border-dashed border-border bg-subtle text-center"
      >
        <span className="flex h-16 w-16 items-center justify-center rounded-full bg-lime text-[#17171a]">
          <svg aria-hidden="true" viewBox="0 0 24 24" className="ml-1 h-7 w-7" fill="currentColor">
            <path d="M8 5v14l11-7z" />
          </svg>
        </span>
        <p className="font-mono text-xs text-muted">
          Demo video goes here. Add <span className="text-text">public/hero.mp4</span>
        </p>
      </div>
    );
  }

  return (
    <div className="group relative overflow-hidden rounded-2xl border border-border bg-code-bg shadow-2xl shadow-black/60">
      <video
        ref={video}
        className="aspect-video w-full object-cover"
        poster={poster}
        muted={muted}
        loop
        playsInline
        preload="metadata"
        onPlay={() => setPlaying(true)}
        onPause={() => setPlaying(false)}
      >
        <source src="/hero.mp4" type="video/mp4" />
        Your browser can&apos;t play this video.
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
        <button
          type="button"
          onClick={() => setMuted((m) => !m)}
          aria-label={muted ? "Turn sound on" : "Turn sound off"}
          aria-pressed={!muted}
          className="flex h-10 w-10 cursor-pointer items-center justify-center rounded-full border border-white/20 bg-black/60 text-white backdrop-blur-sm transition-colors hover:bg-black/80"
        >
          <svg aria-hidden="true" viewBox="0 0 24 24" className="h-4 w-4" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
            <path d="M11 5 6 9H3v6h3l5 4z" fill="currentColor" />
            {muted ? <path d="m16 9 5 6m0-6-5 6" /> : <path d="M16 9a4 4 0 0 1 0 6m2.5-8.5a8 8 0 0 1 0 11" />}
          </svg>
        </button>
      </div>
    </div>
  );
}
