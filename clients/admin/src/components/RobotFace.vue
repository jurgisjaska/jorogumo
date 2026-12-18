<script setup lang="ts">
defineProps<{
  expression: string
  name: string
  speaking?: boolean
  paused?: boolean
}>()
</script>

<template>
  <div
    class="robot-face-shell"
    :data-expression="expression || 'idle'"
    :data-speaking="speaking ? 'true' : 'false'"
    :data-paused="paused ? 'true' : 'false'"
  >
    <svg
      class="robot-face-svg"
      viewBox="0 0 420 260"
      role="img"
      :aria-label="`${name || 'Jorogumo'} facial expression: ${expression || 'idle'}`"
    >
      <defs>
        <clipPath id="admin-left-eye-clip">
          <rect x="96" y="72" width="84" height="86" rx="32" ry="32" />
        </clipPath>
        <clipPath id="admin-right-eye-clip">
          <rect x="240" y="72" width="84" height="86" rx="32" ry="32" />
        </clipPath>
      </defs>

      <g class="face-rig">
        <ellipse class="cheek cheek-left" cx="84" cy="162" rx="22" ry="12" />
        <ellipse class="cheek cheek-right" cx="336" cy="162" rx="22" ry="12" />

        <path class="brow brow-left" d="M 102 56 Q 138 44 174 56" />
        <path class="brow brow-right" d="M 246 56 Q 282 44 318 56" />

        <g class="eye-unit eye-unit-left">
          <g class="eye-blink">
            <g class="eye-normal" clip-path="url(#admin-left-eye-clip)">
              <rect class="eye-fill" x="96" y="72" width="84" height="86" rx="32" ry="32" />
              <g class="pupil-group pupil-left">
                <circle class="eye-pupil" cx="138" cy="116" r="18" />
                <circle class="eye-glint" cx="148" cy="103" r="7" />
                <circle class="eye-glint-sm" cx="128" cy="126" r="3" />
              </g>
              <rect class="lid lid-top lid-top-left" x="66" y="-22" width="144" height="94" rx="14" />
              <ellipse class="lid lid-bottom lid-bottom-left" cx="138" cy="206" rx="64" ry="48" />
            </g>
            <path
              class="eye-heart"
              d="M 138 148 C 138 148 96 122 96 96 C 96 80 108 70 121 70 C 129 70 135 75 138 82 C 141 75 147 70 155 70 C 168 70 180 80 180 96 C 180 122 138 148 138 148 Z"
            />
            <path class="eye-arc" d="M 104 126 Q 138 82 172 126" />
            <path
              class="eye-star"
              d="M 138 72 C 142 98 154 110 180 115 C 154 120 142 132 138 158 C 134 132 122 120 96 115 C 122 110 134 98 138 72 Z"
            />
          </g>
        </g>

        <g class="eye-unit eye-unit-right">
          <g class="eye-blink">
            <g class="eye-normal" clip-path="url(#admin-right-eye-clip)">
              <rect class="eye-fill" x="240" y="72" width="84" height="86" rx="32" ry="32" />
              <g class="pupil-group pupil-right">
                <circle class="eye-pupil" cx="282" cy="116" r="18" />
                <circle class="eye-glint" cx="292" cy="103" r="7" />
                <circle class="eye-glint-sm" cx="272" cy="126" r="3" />
              </g>
              <rect class="lid lid-top lid-top-right" x="210" y="-22" width="144" height="94" rx="14" />
              <ellipse class="lid lid-bottom lid-bottom-right" cx="282" cy="206" rx="64" ry="48" />
            </g>
            <path
              class="eye-heart"
              d="M 282 148 C 282 148 240 122 240 96 C 240 80 252 70 265 70 C 273 70 279 75 282 82 C 285 75 291 70 299 70 C 312 70 324 80 324 96 C 324 122 282 148 282 148 Z"
            />
            <path class="eye-arc" d="M 248 126 Q 282 82 316 126" />
            <path
              class="eye-star"
              d="M 282 72 C 286 98 298 110 324 115 C 298 120 286 132 282 158 C 278 132 266 120 240 115 C 266 110 278 98 282 72 Z"
            />
          </g>
        </g>

        <g class="mouth-group">
          <g class="mouth-variant mouth-idle">
            <path class="mouth-stroke" d="M 182 194 Q 210 212 238 194" />
          </g>
          <g class="mouth-variant mouth-happy">
            <path class="mouth-stroke" d="M 172 190 Q 210 222 248 190" />
          </g>
          <g class="mouth-variant mouth-excited">
            <path class="mouth-cavity" d="M 184 189 Q 210 194 236 189 C 236 214 184 214 184 189 Z" />
          </g>
          <g class="mouth-variant mouth-laughing">
            <path class="mouth-cavity" d="M 182 188 Q 210 193 238 188 C 238 218 182 218 182 188 Z" />
          </g>
          <g class="mouth-variant mouth-playful">
            <path class="mouth-stroke" d="M 182 198 Q 212 216 242 188" />
          </g>
          <g class="mouth-variant mouth-proud">
            <path class="mouth-stroke" d="M 180 196 Q 214 214 242 192" />
          </g>
          <g class="mouth-variant mouth-shy">
            <path class="mouth-stroke" d="M 196 200 Q 210 208 224 200" />
          </g>
          <g class="mouth-variant mouth-skeptical">
            <path class="mouth-stroke" d="M 184 204 Q 210 201 236 194" />
          </g>
          <g class="mouth-variant mouth-bored">
            <path class="mouth-stroke" d="M 184 202 L 236 202" />
          </g>
          <g class="mouth-variant mouth-scared">
            <path class="mouth-stroke" d="M 182 206 Q 191 196 201 204 Q 210 196 219 204 Q 229 196 238 206" />
          </g>
          <g class="mouth-variant mouth-sad">
            <path class="mouth-stroke" d="M 180 212 Q 210 184 240 212" />
          </g>
          <g class="mouth-variant mouth-angry">
            <path class="mouth-stroke" d="M 174 208 L 194 192 L 226 192 L 246 208" />
          </g>
          <g class="mouth-variant mouth-surprised">
            <ellipse class="mouth-cavity" cx="210" cy="200" rx="17" ry="20" />
          </g>
          <g class="mouth-variant mouth-curious">
            <ellipse class="mouth-stroke" cx="216" cy="199" rx="10" ry="7" />
          </g>
          <g class="mouth-variant mouth-confused">
            <path class="mouth-stroke" d="M 174 200 Q 186 188 198 200 T 222 200 T 246 200" />
          </g>
          <g class="mouth-variant mouth-sleepy">
            <ellipse class="mouth-cavity" cx="210" cy="201" rx="12" ry="8" />
          </g>
          <g class="mouth-variant mouth-love">
            <path class="mouth-stroke" d="M 180 192 Q 195 212 210 195 Q 225 212 240 192" />
          </g>
          <g class="mouth-variant mouth-listening">
            <rect class="eq-bar" x="178" y="191" width="8" height="18" rx="4" />
            <rect class="eq-bar" x="192" y="184" width="8" height="32" rx="4" />
            <rect class="eq-bar" x="206" y="180" width="8" height="40" rx="4" />
            <rect class="eq-bar" x="220" y="184" width="8" height="32" rx="4" />
            <rect class="eq-bar" x="234" y="191" width="8" height="18" rx="4" />
          </g>
          <g class="mouth-variant mouth-thinking">
            <path class="mouth-stroke" d="M 192 201 Q 210 195 230 198" />
          </g>
          <g class="mouth-variant mouth-speaking">
            <rect class="mouth-cavity speak-mouth" x="184" y="185" width="52" height="28" rx="14" />
          </g>
          <g class="mouth-variant mouth-speak-happy">
            <path class="mouth-cavity speak-mouth" d="M 178 188 Q 210 197 242 188 C 242 218 178 218 178 188 Z" />
          </g>
          <g class="mouth-variant mouth-speak-sad">
            <path class="mouth-cavity speak-mouth" d="M 182 210 Q 210 184 238 210 Q 210 218 182 210 Z" />
          </g>
          <g class="mouth-variant mouth-speak-angry">
            <path class="mouth-cavity speak-mouth" d="M 178 206 L 194 189 L 226 189 L 242 206 Q 210 212 178 206 Z" />
          </g>
          <g class="mouth-variant mouth-speak-surprised">
            <ellipse class="mouth-cavity speak-mouth" cx="210" cy="199" rx="17" ry="17" />
          </g>
        </g>

        <g class="face-accent accent-excited" fill="#fef08a">
          <path d="M 62 40 C 64 50 67 53 76 54 C 67 55 64 58 62 68 C 60 58 57 55 48 54 C 57 53 60 50 62 40 Z" />
          <path d="M 358 38 C 360 47 363 50 371 51 C 363 52 360 55 358 64 C 356 55 353 52 345 51 C 353 50 356 47 358 38 Z" />
        </g>
        <g class="face-accent accent-proud" fill="#fde68a">
          <path d="M 354 38 C 356 48 359 51 368 52 C 359 53 356 56 354 66 C 352 56 349 53 340 52 C 349 51 352 48 354 38 Z" />
        </g>
        <g class="face-accent accent-scared">
          <path fill="#a5b4fc" d="M 358 44 C 358 44 350 57 350 63 A 8 8 0 0 0 366 63 C 366 57 358 44 358 44 Z" />
        </g>
        <g class="face-accent accent-sad">
          <path fill="#93c5fd" d="M 114 166 C 114 166 107 177 107 182 A 7 7 0 0 0 121 182 C 121 177 114 166 114 166 Z" />
        </g>
        <g class="face-accent accent-surprised" stroke="#fde047" stroke-width="5" stroke-linecap="round">
          <line x1="56" y1="54" x2="70" y2="66" />
          <line x1="68" y1="36" x2="76" y2="52" />
          <line x1="364" y1="54" x2="350" y2="66" />
          <line x1="352" y1="36" x2="344" y2="52" />
        </g>
        <g class="face-accent accent-confused" fill="none" stroke="#fb923c" stroke-width="5" stroke-linecap="round" stroke-linejoin="round">
          <path d="M 352 44 C 352 34 370 34 370 44 C 370 51 361 52 361 59" />
          <circle cx="361" cy="70" r="3" fill="#fb923c" stroke="none" />
        </g>
        <g class="face-accent accent-sleepy" fill="none" stroke="#c4b5fd" stroke-width="4.5" stroke-linecap="round" stroke-linejoin="round">
          <path d="M 340 62 L 354 62 L 340 76 L 354 76" />
          <path d="M 360 36 L 378 36 L 360 54 L 378 54" />
        </g>
        <g class="face-accent accent-love" fill="#fda4af">
          <path d="M 60 66 C 60 66 48 58 48 50 C 48 45 52 42 55 42 C 58 42 59 44 60 46 C 61 44 62 42 65 42 C 68 42 72 45 72 50 C 72 58 60 66 60 66 Z" />
          <path d="M 362 58 C 362 58 352 51 352 45 C 352 41 355 38 358 38 C 360 38 361 40 362 41 C 363 40 364 38 366 38 C 369 38 372 41 372 45 C 372 51 362 58 362 58 Z" />
        </g>
        <g class="face-accent accent-thinking" fill="#fbbf24">
          <circle class="think-dot" cx="344" cy="58" r="4.5" />
          <circle class="think-dot" cx="360" cy="48" r="5.5" />
          <circle class="think-dot" cx="378" cy="40" r="6.5" />
        </g>
      </g>
    </svg>
  </div>
</template>

<style scoped>
.robot-face-shell {
  --face-visor: #090d16;
  --face-frame: #1b2234;
  --face-color: #5eead4;
  --face-glow: rgba(94, 234, 212, 0.38);
  --face-pupil: #07131a;
  --face-cheek: #fb7185;
  --face-spring: cubic-bezier(0.34, 1.56, 0.64, 1);
  --face-ease: cubic-bezier(0.22, 1, 0.36, 1);

  position: relative;
  width: 100%;
  aspect-ratio: 420 / 260;
  border-radius: 1.25rem;
  background: radial-gradient(
    circle at 50% 44%,
    color-mix(in srgb, var(--face-color) 14%, var(--face-visor)) 0%,
    var(--face-visor) 72%
  );
  border: 2px solid color-mix(in srgb, var(--face-color) 28%, var(--face-frame));
  box-shadow:
    0 12px 32px rgba(0, 0, 0, 0.35),
    0 0 28px var(--face-glow),
    inset 0 0 24px rgba(0, 0, 0, 0.65);
  overflow: hidden;
  transition: border-color 0.35s ease, box-shadow 0.35s ease;
}

@supports (transition-timing-function: linear(0, 1)) {
  .robot-face-shell {
    --face-spring: linear(
      0, 0.012 1%, 0.05 2%, 0.2 4.5%, 0.92 14%, 1.12 20%,
      1.14 24%, 1.07 32%, 0.98 44%, 0.97 50%, 1.01 66%, 1
    );
  }
}

.robot-face-shell::after {
  content: "";
  position: absolute;
  inset: 0;
  pointer-events: none;
  background:
    linear-gradient(180deg, rgba(255, 255, 255, 0.06) 0%, transparent 28%),
    repeating-linear-gradient(
      0deg,
      rgba(255, 255, 255, 0.018) 0px,
      rgba(255, 255, 255, 0.018) 1px,
      transparent 1px,
      transparent 4px
    );
  border-radius: inherit;
}

.robot-face-svg {
  display: block;
  width: 100%;
  height: 100%;
}

.face-rig,
.eye-unit,
.eye-blink,
.eye-normal,
.eye-heart,
.eye-arc,
.eye-star,
.pupil-group,
.lid,
.brow,
.cheek,
.mouth-variant,
.face-accent {
  transform-box: fill-box;
  transform-origin: center;
}

.face-rig { transition: transform 0.55s var(--face-spring); }
.eye-unit { transition: transform 0.45s var(--face-spring); }
.eye-fill { fill: var(--face-color); filter: drop-shadow(0 0 12px var(--face-glow)); transition: fill 0.3s ease, opacity 0.25s ease; }
.eye-pupil { fill: var(--face-pupil); opacity: 0.32; transition: transform 0.35s var(--face-ease), opacity 0.25s ease; }
.eye-glint { fill: #ffffff; opacity: 0.92; }
.eye-glint-sm { fill: #ffffff; opacity: 0.6; }
.pupil-group { transition: transform 0.4s var(--face-spring); }
.eye-normal { transition: opacity 0.25s ease, transform 0.4s var(--face-spring); }
.eye-heart,
.eye-star { fill: var(--face-color); filter: drop-shadow(0 0 14px var(--face-glow)); opacity: 0; transform: scale(0.45); transition: opacity 0.25s ease, transform 0.5s var(--face-spring), fill 0.3s ease; }
.eye-arc { fill: none; stroke: var(--face-color); stroke-width: 15; stroke-linecap: round; filter: drop-shadow(0 0 12px var(--face-glow)); opacity: 0; transform: scale(0.55); transition: opacity 0.25s ease, transform 0.45s var(--face-spring), stroke 0.3s ease; }
.lid { fill: var(--face-visor); transition: transform 0.42s var(--face-spring); }
.brow { fill: none; stroke: var(--face-color); stroke-width: 9; stroke-linecap: round; opacity: 0.5; filter: drop-shadow(0 0 8px var(--face-glow)); transition: transform 0.45s var(--face-spring), stroke 0.3s ease, opacity 0.25s ease; }
.cheek { fill: var(--face-cheek); opacity: 0; filter: blur(5px); transition: opacity 0.35s ease, transform 0.45s var(--face-spring); }
.mouth-variant { opacity: 0; transform: scale(0.75); transition: opacity 0.22s ease, transform 0.42s var(--face-spring); }
.mouth-stroke { fill: none; stroke: var(--face-color); stroke-width: 8; stroke-linecap: round; stroke-linejoin: round; filter: drop-shadow(0 0 8px var(--face-glow)); transition: stroke 0.3s ease; }
.mouth-cavity { fill: color-mix(in srgb, var(--face-color) 20%, var(--face-visor)); stroke: var(--face-color); stroke-width: 7; stroke-linejoin: round; filter: drop-shadow(0 0 8px var(--face-glow)); transition: stroke 0.3s ease, fill 0.3s ease; }
.face-accent { opacity: 0; transform: scale(0.7); transition: opacity 0.3s ease, transform 0.45s var(--face-spring); }
.eq-bar { fill: var(--face-color); transform-box: fill-box; transform-origin: center; transition: fill 0.3s ease; }
.speak-mouth { transform-box: fill-box; transform-origin: center; }

.robot-face-shell[data-expression="idle"] .mouth-idle { opacity: 1; transform: scale(1); }

.robot-face-shell[data-expression="happy"] { --face-color: #4ade80; --face-glow: rgba(74, 222, 128, 0.42); }
.robot-face-shell[data-expression="happy"] .face-rig { transform: translateY(-2px); }
.robot-face-shell[data-expression="happy"] .eye-unit { transform: scale(1.03, 1.02); }
.robot-face-shell[data-expression="happy"] .lid-bottom { transform: translateY(-24px); }
.robot-face-shell[data-expression="happy"] .pupil-group { transform: translateY(-4px); }
.robot-face-shell[data-expression="happy"] .brow { opacity: 0.72; transform: translateY(-7px); }
.robot-face-shell[data-expression="happy"] .cheek { opacity: 0.45; }
.robot-face-shell[data-expression="happy"] .mouth-happy { opacity: 1; transform: scale(1); }

.robot-face-shell[data-expression="excited"] { --face-color: #facc15; --face-glow: rgba(250, 204, 21, 0.54); }
.robot-face-shell[data-expression="excited"] .face-rig { transform: translateY(-4px); }
.robot-face-shell[data-expression="excited"] .eye-normal { opacity: 0; transform: scale(0.6); }
.robot-face-shell[data-expression="excited"] .eye-star { opacity: 1; transform: scale(1); }
.robot-face-shell[data-expression="excited"] .brow { opacity: 0.92; transform: translateY(-14px); }
.robot-face-shell[data-expression="excited"] .cheek { opacity: 0.55; }
.robot-face-shell[data-expression="excited"] .mouth-excited { opacity: 1; transform: scale(1); }
.robot-face-shell[data-expression="excited"] .accent-excited { opacity: 0.95; transform: scale(1); }

.robot-face-shell[data-expression="laughing"] { --face-color: #34d399; --face-glow: rgba(52, 211, 153, 0.48); }
.robot-face-shell[data-expression="laughing"] .face-rig { transform: translateY(-2px); }
.robot-face-shell[data-expression="laughing"] .eye-normal { opacity: 0; transform: scale(0.7); }
.robot-face-shell[data-expression="laughing"] .eye-arc { opacity: 1; transform: scale(1); }
.robot-face-shell[data-expression="laughing"] .brow { opacity: 0.85; transform: translateY(-10px); }
.robot-face-shell[data-expression="laughing"] .cheek { opacity: 0.65; }
.robot-face-shell[data-expression="laughing"] .mouth-laughing { opacity: 1; transform: scale(1); }

.robot-face-shell[data-expression="playful"] { --face-color: #f472b6; --face-glow: rgba(244, 114, 182, 0.48); }
.robot-face-shell[data-expression="playful"] .face-rig { transform: rotate(3deg) translateY(-2px); }
.robot-face-shell[data-expression="playful"] .eye-unit-left { transform: scale(1.06); }
.robot-face-shell[data-expression="playful"] .pupil-left { transform: translate(8px, -2px); }
.robot-face-shell[data-expression="playful"] .eye-unit-right .eye-normal { opacity: 0; transform: scale(0.7); }
.robot-face-shell[data-expression="playful"] .eye-unit-right .eye-arc { opacity: 1; transform: scale(1); }
.robot-face-shell[data-expression="playful"] .brow-left { opacity: 0.9; transform: translateY(-10px) rotate(-6deg); }
.robot-face-shell[data-expression="playful"] .brow-right { opacity: 0.85; transform: translateY(-4px) rotate(6deg); }
.robot-face-shell[data-expression="playful"] .cheek { opacity: 0.55; }
.robot-face-shell[data-expression="playful"] .mouth-playful { opacity: 1; transform: scale(1); }

.robot-face-shell[data-expression="proud"] { --face-color: #fbbf24; --face-glow: rgba(251, 191, 36, 0.48); }
.robot-face-shell[data-expression="proud"] .face-rig { transform: translateY(-5px) rotate(-2deg); }
.robot-face-shell[data-expression="proud"] .lid-top { transform: translateY(14px); }
.robot-face-shell[data-expression="proud"] .lid-bottom { transform: translateY(-22px); }
.robot-face-shell[data-expression="proud"] .brow-left { opacity: 0.95; transform: translateY(-10px) rotate(-5deg); }
.robot-face-shell[data-expression="proud"] .brow-right { opacity: 0.95; transform: translateY(-10px) rotate(5deg); }
.robot-face-shell[data-expression="proud"] .cheek { opacity: 0.35; }
.robot-face-shell[data-expression="proud"] .mouth-proud { opacity: 1; transform: scale(1); }
.robot-face-shell[data-expression="proud"] .accent-proud { opacity: 0.95; transform: scale(1); }

.robot-face-shell[data-expression="shy"] { --face-color: #fda4af; --face-glow: rgba(253, 164, 175, 0.42); }
.robot-face-shell[data-expression="shy"] .face-rig { transform: translateY(4px) rotate(-3deg); }
.robot-face-shell[data-expression="shy"] .eye-unit { transform: scale(0.96, 0.98); }
.robot-face-shell[data-expression="shy"] .lid-top { transform: translateY(12px); }
.robot-face-shell[data-expression="shy"] .lid-bottom { transform: translateY(-14px); }
.robot-face-shell[data-expression="shy"] .pupil-group { transform: translate(-12px, 6px); }
.robot-face-shell[data-expression="shy"] .brow-left { opacity: 0.85; transform: translateY(-4px) rotate(-14deg); }
.robot-face-shell[data-expression="shy"] .brow-right { opacity: 0.85; transform: translateY(-4px) rotate(14deg); }
.robot-face-shell[data-expression="shy"] .cheek { opacity: 0.85; transform: scale(1.18); }
.robot-face-shell[data-expression="shy"] .mouth-shy { opacity: 1; transform: scale(1); }

.robot-face-shell[data-expression="skeptical"] { --face-color: #22d3ee; --face-glow: rgba(34, 211, 238, 0.44); }
.robot-face-shell[data-expression="skeptical"] .face-rig { transform: rotate(2deg); }
.robot-face-shell[data-expression="skeptical"] .eye-unit-right { transform: scale(1.06); }
.robot-face-shell[data-expression="skeptical"] .lid-top-left { transform: translateY(28px) rotate(6deg); }
.robot-face-shell[data-expression="skeptical"] .lid-bottom-left { transform: translateY(-20px); }
.robot-face-shell[data-expression="skeptical"] .pupil-group { transform: translate(14px, -2px); }
.robot-face-shell[data-expression="skeptical"] .brow-left { opacity: 0.98; transform: translateY(10px) rotate(10deg); }
.robot-face-shell[data-expression="skeptical"] .brow-right { opacity: 0.98; transform: translateY(-16px) rotate(-8deg); }
.robot-face-shell[data-expression="skeptical"] .mouth-skeptical { opacity: 1; transform: scale(1); }

.robot-face-shell[data-expression="bored"] { --face-color: #94a3b8; --face-glow: rgba(148, 163, 184, 0.34); }
.robot-face-shell[data-expression="bored"] .face-rig { transform: translateY(4px); }
.robot-face-shell[data-expression="bored"] .lid-top { transform: translateY(42px); }
.robot-face-shell[data-expression="bored"] .pupil-group { transform: translate(10px, 6px); }
.robot-face-shell[data-expression="bored"] .brow { opacity: 0.7; transform: translateY(16px); }
.robot-face-shell[data-expression="bored"] .mouth-bored { opacity: 1; transform: scale(1); }

.robot-face-shell[data-expression="scared"] { --face-color: #818cf8; --face-glow: rgba(129, 140, 248, 0.46); }
.robot-face-shell[data-expression="scared"] .face-rig { transform: translateY(3px) scale(0.97); }
.robot-face-shell[data-expression="scared"] .eye-unit { transform: scale(1.1, 1.12); }
.robot-face-shell[data-expression="scared"] .eye-pupil { transform: scale(0.46); opacity: 0.52; }
.robot-face-shell[data-expression="scared"] .pupil-group { transform: translateY(2px); }
.robot-face-shell[data-expression="scared"] .brow-left { opacity: 0.95; transform: translateY(-14px) rotate(-18deg); }
.robot-face-shell[data-expression="scared"] .brow-right { opacity: 0.95; transform: translateY(-14px) rotate(18deg); }
.robot-face-shell[data-expression="scared"] .mouth-scared { opacity: 1; transform: scale(1); }
.robot-face-shell[data-expression="scared"] .accent-scared { opacity: 0.95; transform: scale(1); }

.robot-face-shell[data-expression="sad"] { --face-color: #60a5fa; --face-glow: rgba(96, 165, 250, 0.38); }
.robot-face-shell[data-expression="sad"] .face-rig { transform: translateY(6px); }
.robot-face-shell[data-expression="sad"] .lid-top-left { transform: translateY(28px) rotate(-18deg); }
.robot-face-shell[data-expression="sad"] .lid-top-right { transform: translateY(28px) rotate(18deg); }
.robot-face-shell[data-expression="sad"] .pupil-group { transform: translateY(11px); }
.robot-face-shell[data-expression="sad"] .brow-left { opacity: 0.95; transform: translateY(-2px) rotate(-18deg); }
.robot-face-shell[data-expression="sad"] .brow-right { opacity: 0.95; transform: translateY(-2px) rotate(18deg); }
.robot-face-shell[data-expression="sad"] .mouth-sad { opacity: 1; transform: scale(1); }
.robot-face-shell[data-expression="sad"] .accent-sad { opacity: 0.95; transform: scale(1); }

.robot-face-shell[data-expression="angry"] { --face-color: #f87171; --face-glow: rgba(248, 113, 113, 0.55); }
.robot-face-shell[data-expression="angry"] .face-rig { transform: scale(1.03); }
.robot-face-shell[data-expression="angry"] .lid-top-left { transform: translateY(30px) rotate(20deg); }
.robot-face-shell[data-expression="angry"] .lid-top-right { transform: translateY(30px) rotate(-20deg); }
.robot-face-shell[data-expression="angry"] .lid-bottom { transform: translateY(-12px); }
.robot-face-shell[data-expression="angry"] .eye-pupil { transform: scale(0.74); opacity: 0.45; }
.robot-face-shell[data-expression="angry"] .brow-left { opacity: 1; transform: translateY(14px) rotate(20deg); }
.robot-face-shell[data-expression="angry"] .brow-right { opacity: 1; transform: translateY(14px) rotate(-20deg); }
.robot-face-shell[data-expression="angry"] .mouth-angry { opacity: 1; transform: scale(1); }

.robot-face-shell[data-expression="surprised"] { --face-color: #fde047; --face-glow: rgba(253, 224, 71, 0.52); }
.robot-face-shell[data-expression="surprised"] .face-rig { transform: translateY(-4px); }
.robot-face-shell[data-expression="surprised"] .eye-unit { transform: scale(1.13, 1.16); }
.robot-face-shell[data-expression="surprised"] .eye-pupil { transform: scale(0.55); opacity: 0.45; }
.robot-face-shell[data-expression="surprised"] .brow { opacity: 1; transform: translateY(-18px); }
.robot-face-shell[data-expression="surprised"] .mouth-surprised { opacity: 1; transform: scale(1); }
.robot-face-shell[data-expression="surprised"] .accent-surprised { opacity: 0.95; transform: scale(1); }

.robot-face-shell[data-expression="curious"] { --face-color: #38bdf8; --face-glow: rgba(56, 189, 248, 0.48); }
.robot-face-shell[data-expression="curious"] .face-rig { transform: rotate(-4.5deg); }
.robot-face-shell[data-expression="curious"] .eye-unit-left { transform: scale(1.1); }
.robot-face-shell[data-expression="curious"] .eye-unit-right { transform: scale(0.92); }
.robot-face-shell[data-expression="curious"] .lid-bottom-right { transform: translateY(-18px); }
.robot-face-shell[data-expression="curious"] .pupil-group { transform: translate(10px, -8px); }
.robot-face-shell[data-expression="curious"] .brow-left { opacity: 0.95; transform: translateY(-15px) rotate(-7deg); }
.robot-face-shell[data-expression="curious"] .brow-right { opacity: 0.9; transform: translateY(3px) rotate(8deg); }
.robot-face-shell[data-expression="curious"] .mouth-curious { opacity: 1; transform: scale(1); }

.robot-face-shell[data-expression="confused"] { --face-color: #fb923c; --face-glow: rgba(251, 146, 60, 0.45); }
.robot-face-shell[data-expression="confused"] .face-rig { transform: rotate(3.5deg); }
.robot-face-shell[data-expression="confused"] .eye-unit-right { transform: scale(1.08); }
.robot-face-shell[data-expression="confused"] .lid-top-left { transform: translateY(24px) rotate(10deg); }
.robot-face-shell[data-expression="confused"] .lid-bottom-left { transform: translateY(-16px); }
.robot-face-shell[data-expression="confused"] .pupil-left { transform: translate(-6px, -4px); }
.robot-face-shell[data-expression="confused"] .pupil-right { transform: translate(7px, 5px); }
.robot-face-shell[data-expression="confused"] .brow-left { opacity: 0.95; transform: translateY(9px) rotate(14deg); }
.robot-face-shell[data-expression="confused"] .brow-right { opacity: 0.95; transform: translateY(-15px) rotate(-10deg); }
.robot-face-shell[data-expression="confused"] .mouth-confused { opacity: 1; transform: scale(1); }
.robot-face-shell[data-expression="confused"] .accent-confused { opacity: 0.95; transform: scale(1); }

.robot-face-shell[data-expression="sleepy"] { --face-color: #a78bfa; --face-glow: rgba(167, 139, 250, 0.32); }
.robot-face-shell[data-expression="sleepy"] .face-rig { transform: translateY(6px); }
.robot-face-shell[data-expression="sleepy"] .eye-fill { opacity: 0.8; }
.robot-face-shell[data-expression="sleepy"] .lid-top { transform: translateY(52px); }
.robot-face-shell[data-expression="sleepy"] .lid-bottom { transform: translateY(-12px); }
.robot-face-shell[data-expression="sleepy"] .pupil-group { transform: translateY(8px); }
.robot-face-shell[data-expression="sleepy"] .brow { opacity: 0.42; transform: translateY(10px); }
.robot-face-shell[data-expression="sleepy"] .mouth-sleepy { opacity: 1; transform: scale(1); }
.robot-face-shell[data-expression="sleepy"] .accent-sleepy { opacity: 0.9; transform: scale(1); }

.robot-face-shell[data-expression="love"] { --face-color: #fb7185; --face-glow: rgba(251, 113, 133, 0.56); }
.robot-face-shell[data-expression="love"] .face-rig { transform: translateY(-3px); }
.robot-face-shell[data-expression="love"] .eye-normal { opacity: 0; transform: scale(0.6); }
.robot-face-shell[data-expression="love"] .eye-heart { opacity: 1; transform: scale(1); }
.robot-face-shell[data-expression="love"] .brow { opacity: 0.85; transform: translateY(-12px); }
.robot-face-shell[data-expression="love"] .cheek { opacity: 0.78; }
.robot-face-shell[data-expression="love"] .mouth-love { opacity: 1; transform: scale(1); }
.robot-face-shell[data-expression="love"] .accent-love { opacity: 0.95; transform: scale(1); }

.robot-face-shell[data-expression="listening"] { --face-color: #38bdf8; --face-glow: rgba(56, 189, 248, 0.56); }
.robot-face-shell[data-expression="listening"] .eye-unit { transform: scale(1.06); }
.robot-face-shell[data-expression="listening"] .brow { opacity: 0.88; transform: translateY(-9px); }
.robot-face-shell[data-expression="listening"] .mouth-listening { opacity: 1; transform: scale(1); }

.robot-face-shell[data-expression="thinking"] { --face-color: #fbbf24; --face-glow: rgba(251, 191, 36, 0.46); }
.robot-face-shell[data-expression="thinking"] .lid-top-left { transform: translateY(15px) rotate(6deg); }
.robot-face-shell[data-expression="thinking"] .lid-bottom { transform: translateY(-22px); }
.robot-face-shell[data-expression="thinking"] .pupil-group { transform: translate(14px, -13px); }
.robot-face-shell[data-expression="thinking"] .brow-left { opacity: 0.92; transform: translateY(4px) rotate(8deg); }
.robot-face-shell[data-expression="thinking"] .brow-right { opacity: 0.92; transform: translateY(-10px) rotate(-6deg); }
.robot-face-shell[data-expression="thinking"] .mouth-thinking { opacity: 1; transform: scale(1); }
.robot-face-shell[data-expression="thinking"] .accent-thinking { opacity: 0.95; transform: scale(1); }

.robot-face-shell[data-expression="speaking"] { --face-color: #2dd4bf; --face-glow: rgba(45, 212, 191, 0.48); }
.robot-face-shell[data-expression="speaking"] .eye-unit { transform: scale(1.03); }
.robot-face-shell[data-expression="speaking"] .lid-bottom { transform: translateY(-10px); }
.robot-face-shell[data-expression="speaking"] .brow { opacity: 0.82; transform: translateY(-7px); }
.robot-face-shell[data-expression="speaking"] .mouth-speaking { opacity: 1; transform: scale(1); }

.robot-face-shell[data-speaking="true"] .mouth-variant { opacity: 0; transform: scale(0.75); }
.robot-face-shell[data-speaking="true"] .mouth-speaking { opacity: 1; transform: scale(1); }
.robot-face-shell[data-speaking="true"][data-expression="happy"] .mouth-speaking,
.robot-face-shell[data-speaking="true"][data-expression="excited"] .mouth-speaking,
.robot-face-shell[data-speaking="true"][data-expression="laughing"] .mouth-speaking,
.robot-face-shell[data-speaking="true"][data-expression="love"] .mouth-speaking,
.robot-face-shell[data-speaking="true"][data-expression="playful"] .mouth-speaking,
.robot-face-shell[data-speaking="true"][data-expression="proud"] .mouth-speaking,
.robot-face-shell[data-speaking="true"][data-expression="sad"] .mouth-speaking,
.robot-face-shell[data-speaking="true"][data-expression="scared"] .mouth-speaking,
.robot-face-shell[data-speaking="true"][data-expression="shy"] .mouth-speaking,
.robot-face-shell[data-speaking="true"][data-expression="angry"] .mouth-speaking,
.robot-face-shell[data-speaking="true"][data-expression="skeptical"] .mouth-speaking,
.robot-face-shell[data-speaking="true"][data-expression="surprised"] .mouth-speaking,
.robot-face-shell[data-speaking="true"][data-expression="curious"] .mouth-speaking { opacity: 0; transform: scale(0.75); }
.robot-face-shell[data-speaking="true"][data-expression="happy"] .mouth-speak-happy,
.robot-face-shell[data-speaking="true"][data-expression="excited"] .mouth-speak-happy,
.robot-face-shell[data-speaking="true"][data-expression="laughing"] .mouth-speak-happy,
.robot-face-shell[data-speaking="true"][data-expression="love"] .mouth-speak-happy,
.robot-face-shell[data-speaking="true"][data-expression="playful"] .mouth-speak-happy,
.robot-face-shell[data-speaking="true"][data-expression="proud"] .mouth-speak-happy { opacity: 1; transform: scale(1); }
.robot-face-shell[data-speaking="true"][data-expression="sad"] .mouth-speak-sad,
.robot-face-shell[data-speaking="true"][data-expression="scared"] .mouth-speak-sad,
.robot-face-shell[data-speaking="true"][data-expression="shy"] .mouth-speak-sad { opacity: 1; transform: scale(1); }
.robot-face-shell[data-speaking="true"][data-expression="angry"] .mouth-speak-angry,
.robot-face-shell[data-speaking="true"][data-expression="skeptical"] .mouth-speak-angry { opacity: 1; transform: scale(1); }
.robot-face-shell[data-speaking="true"][data-expression="surprised"] .mouth-speak-surprised,
.robot-face-shell[data-speaking="true"][data-expression="curious"] .mouth-speak-surprised { opacity: 1; transform: scale(1); }

@media (prefers-reduced-motion: no-preference) {
  .robot-face-shell:not([data-paused="true"])[data-expression="idle"] .eye-blink,
  .robot-face-shell:not([data-paused="true"])[data-expression="happy"] .eye-blink,
  .robot-face-shell:not([data-paused="true"])[data-expression="proud"] .eye-blink,
  .robot-face-shell:not([data-paused="true"])[data-expression="shy"] .eye-blink,
  .robot-face-shell:not([data-paused="true"])[data-expression="skeptical"] .eye-blink,
  .robot-face-shell:not([data-paused="true"])[data-expression="speaking"] .eye-blink,
  .robot-face-shell:not([data-paused="true"])[data-expression="listening"] .eye-blink,
  .robot-face-shell:not([data-paused="true"])[data-expression="curious"] .eye-blink,
  .robot-face-shell:not([data-paused="true"])[data-expression="playful"] .eye-unit-left .eye-blink {
    animation: face-blink 4.8s ease-in-out infinite;
  }
  .robot-face-shell:not([data-paused="true"])[data-expression="happy"] .face-rig { animation: face-happy-bob 2.6s ease-in-out infinite; }
  .robot-face-shell:not([data-paused="true"])[data-expression="excited"] .eye-star { animation: face-twinkle 1.6s ease-in-out infinite; }
  .robot-face-shell:not([data-paused="true"])[data-expression="excited"] .accent-excited { animation: face-float 2.2s ease-in-out infinite; }
  .robot-face-shell:not([data-paused="true"])[data-expression="laughing"] .face-rig { animation: face-giggle 1.2s ease-in-out infinite; }
  .robot-face-shell:not([data-paused="true"])[data-expression="proud"] .accent-proud { animation: face-twinkle 2.4s ease-in-out infinite; }
  .robot-face-shell:not([data-paused="true"])[data-expression="shy"] .face-rig { animation: face-shy-sway 3.4s ease-in-out infinite; }
  .robot-face-shell:not([data-paused="true"])[data-expression="scared"] .face-rig { animation: face-shiver 0.9s ease-in-out infinite; }
  .robot-face-shell:not([data-paused="true"])[data-expression="scared"] .accent-scared { animation: face-float 2.2s ease-in-out infinite; }
  .robot-face-shell:not([data-paused="true"])[data-expression="love"] .eye-heart { animation: face-heartbeat 1.4s ease-in-out infinite; }
  .robot-face-shell:not([data-paused="true"])[data-expression="love"] .accent-love { animation: face-float 2.6s ease-in-out infinite; }
  .robot-face-shell:not([data-paused="true"])[data-expression="sleepy"] .face-rig { animation: face-breathe 3.6s ease-in-out infinite; }
  .robot-face-shell:not([data-paused="true"])[data-expression="sleepy"] .accent-sleepy { animation: face-float 3.2s ease-in-out infinite; }
  .robot-face-shell:not([data-paused="true"])[data-expression="speaking"] .speak-mouth,
  .robot-face-shell:not([data-paused="true"])[data-speaking="true"] .speak-mouth { animation: face-talk 0.72s ease-in-out infinite; }
  .robot-face-shell:not([data-paused="true"])[data-expression="listening"] .eq-bar { animation: face-eq 1.1s ease-in-out infinite; }
  .robot-face-shell:not([data-paused="true"])[data-expression="listening"] .eq-bar:nth-child(2) { animation-delay: 0.14s; }
  .robot-face-shell:not([data-paused="true"])[data-expression="listening"] .eq-bar:nth-child(3) { animation-delay: 0.28s; }
  .robot-face-shell:not([data-paused="true"])[data-expression="listening"] .eq-bar:nth-child(4) { animation-delay: 0.18s; }
  .robot-face-shell:not([data-paused="true"])[data-expression="listening"] .eq-bar:nth-child(5) { animation-delay: 0.08s; }
  .robot-face-shell:not([data-paused="true"])[data-expression="thinking"] .think-dot { animation: face-dot 1.4s ease-in-out infinite; }
  .robot-face-shell:not([data-paused="true"])[data-expression="thinking"] .think-dot:nth-child(2) { animation-delay: 0.22s; }
  .robot-face-shell:not([data-paused="true"])[data-expression="thinking"] .think-dot:nth-child(3) { animation-delay: 0.44s; }
}

@media (prefers-reduced-motion: reduce) {
  .face-rig,
  .eye-unit,
  .eye-normal,
  .eye-heart,
  .eye-arc,
  .eye-star,
  .pupil-group,
  .lid,
  .brow,
  .mouth-variant,
  .face-accent {
    transition-duration: 0.15s;
    transition-timing-function: ease-out;
  }
}

@keyframes face-blink {
  0%, 92%, 100% { transform: scaleY(1); }
  95.5% { transform: scaleY(0.06); }
}
@keyframes face-happy-bob {
  0%, 100% { transform: translateY(-2px); }
  50% { transform: translateY(-6px); }
}
@keyframes face-giggle {
  0%, 100% { transform: translateY(-2px); }
  25% { transform: translateY(-7px); }
  50% { transform: translateY(-2px); }
  75% { transform: translateY(-5px); }
}
@keyframes face-twinkle {
  0%, 100% { transform: scale(1) rotate(0deg); }
  50% { transform: scale(1.08) rotate(5deg); }
}
@keyframes face-shy-sway {
  0%, 100% { transform: translateY(4px) rotate(-3deg); }
  50% { transform: translateY(4px) rotate(-1deg); }
}
@keyframes face-shiver {
  0%, 100% { transform: translate(0, 3px) scale(0.97); }
  25% { transform: translate(-1.5px, 3px) scale(0.97); }
  75% { transform: translate(1.5px, 3px) scale(0.97); }
}
@keyframes face-heartbeat {
  0%, 100% { transform: scale(1); }
  35% { transform: scale(1.09); }
  60% { transform: scale(0.98); }
}
@keyframes face-breathe {
  0%, 100% { transform: translateY(6px) scale(1); }
  50% { transform: translateY(10px) scale(0.99); }
}
@keyframes face-float {
  0%, 100% { transform: translateY(0); }
  50% { transform: translateY(-7px); }
}
@keyframes face-talk {
  0%, 100% { transform: scaleY(0.45) scaleX(0.95); }
  28% { transform: scaleY(1.05) scaleX(1.04); }
  55% { transform: scaleY(0.62) scaleX(0.92); }
  78% { transform: scaleY(0.92) scaleX(1.02); }
}
@keyframes face-eq {
  0%, 100% { transform: scaleY(0.42); }
  50% { transform: scaleY(1.15); }
}
@keyframes face-dot {
  0%, 100% { opacity: 0.35; transform: translateY(0); }
  50% { opacity: 1; transform: translateY(-4px); }
}
</style>
