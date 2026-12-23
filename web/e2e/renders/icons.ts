import { png } from './png';
import { Api, expectStatus, mainProject, patient } from './seed';

/** How much of the pixel a shape covers, from 4 x 4 points in it, so that its edges are smooth. */
function covered(x: number, y: number, inside: (x: number, y: number) => boolean): number {
  let n = 0;
  for (let i = 0; i < 16; i++) if (inside(x + ((i % 4) + 0.5) / 4, y + (Math.floor(i / 4) + 0.5) / 4)) n++;
  return n / 16;
}

const SIDE = 128;

/** A logo with a transparent ground, as most are: a teal hexagon with an open chevron. */
function projectLogo(): Buffer {
  const inside = (px: number, py: number): boolean => {
    const x = Math.abs(px - SIDE / 2);
    const y = Math.abs(py - SIDE / 2);
    const hexagon = x <= 48 && y <= 56 - x * 0.58;
    const ribbon = Math.abs(py - 48 - x * 0.75) < 8 && x < 30;
    return hexagon && !ribbon;
  };
  return png(SIDE, (x, y) => [0x0f, 0x76, 0x6e, Math.round(255 * covered(x, y, inside))]);
}

/** A picture that fills its square: three white bars on violet. */
function repositoryLogo(): Buffer {
  const inside = (x: number, y: number): boolean => {
    const bar = Math.floor((x - 26) / 28);
    return bar >= 0 && bar < 3 && (x - 26) % 28 < 20 && y < 100 && y > 76 - bar * 24;
  };
  return png(SIDE, (x, y) => {
    const a = covered(x, y, inside);
    return [0x6d, 0x28, 0xd9].map((c) => Math.round(c + (255 - c) * a));
  });
}

/** One project and one repository have an icon of their own (R-UI-051), every other one its letter or its format's icon. */
export async function seedIcons(admin: Api): Promise<void> {
  const project = `/api/v1/projects/${mainProject}`;
  for (const [owner, image] of [
    [project, projectLogo()],
    [`${project}/repositories/npm-internal`, repositoryLogo()],
  ] as const) {
    const res = await patient(() => admin.put(`${owner}/avatar`, image, { 'Content-Type': 'image/png' }));
    await expectStatus(res, [200], `the icon of ${owner}`);
  }
}
