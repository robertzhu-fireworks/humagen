import { useEntryAgent } from "@humagen/web/entryAgent";
import { HumagenMark, type HumagenMarkMotion } from "@humagen/web/HumagenMark";
import type { Branding } from "./branding.ts";

/**
 * The workspace's logo, in the theme's variant when it has one, or
 * Humagen's mark when it sets none. Until the
 * branding is read the place is kept empty, so one mark never flashes in
 * for another. A place with no branding at hand leaves it out, and draws
 * the logo branding gave every mark (`setEntryAgent`).
 *
 * `motion` moves Humagen's mark, as Home's headline asks. A workspace's own
 * logo is always still.
 */
export function BrandMark({
  branding,
  prominent = false,
  size: given,
  motion,
}: {
  branding?: Branding | null;
  prominent?: boolean;
  /** A size other than the sidebar's 26px or Home's 36px. */
  size?: number;
  motion?: HumagenMarkMotion;
}) {
  const told = useEntryAgent().logo;
  const size = given ?? (prominent ? 36 : 26);
  if (branding === null) return <span aria-hidden style={{ width: size, height: size }} />;
  const logo = branding ? branding.logo : told?.src;
  const dark = branding ? branding.logo_dark : told?.dark;
  if (!logo) return <HumagenMark size={size} motion={motion} />;
  const alt = !branding || branding.wordmark ? "" : branding.logo_alt;
  const img = `w-auto shrink-0 object-contain ${given ? "max-w-32" : prominent ? "h-9 max-w-24" : "h-[26px] max-w-32"}`;
  const style = given ? { height: given } : undefined;
  if (!dark) return <img src={logo} alt={alt} className={img} style={style} />;
  // One per theme, so a logo in dark ink is not lost on a dark sidebar.
  return (
    <>
      <img src={logo} alt={alt} className={`${img} dark:hidden`} style={style} />
      <img src={dark} alt={alt} className={`${img} hidden dark:block`} style={style} />
    </>
  );
}
