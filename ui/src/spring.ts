// Every surface in the arena moves on this one critically damped spring. It
// answers at once, never overshoots and keeps its speed when interrupted.
// --spring in scene.css is the same curve, sampled for CSS transitions.
const OMEGA = 14;

export interface Spring { x: number; v: number; to: number }

/** Advances by dt seconds. Returns true once the spring has come to rest. */
export function advance(spring: Spring, dt: number): boolean {
  const y = spring.x - spring.to;
  const c = spring.v + OMEGA * y;
  const decay = Math.exp(-OMEGA * dt);
  spring.x = spring.to + (y + c * dt) * decay;
  spring.v = (spring.v - OMEGA * c * dt) * decay;
  if (Math.abs(spring.x - spring.to) > .0008 || Math.abs(spring.v) > .02) return false;
  spring.x = spring.to;
  spring.v = 0;
  return true;
}
