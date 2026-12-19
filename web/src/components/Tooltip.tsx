import { createContext, useCallback, useContext, useState, type FocusEvent, type PointerEvent, type ReactNode } from "react";

/**
 * Bitta umumiy tooltip butun ilova uchun. Grafik elementi faqat `useTip()(content)`
 * natijasini o'ziga yoyadi:
 *
 *   const tip = useTip();
 *   <rect {...tip(<TipValue value="5 soat" label="Dushanba" />)} />
 *
 * Sichqoncha bilan ham, klaviatura (Tab) bilan ham ishlaydi.
 */
interface TipState {
  content: ReactNode;
  x: number;
  y: number;
}

const TipContext = createContext<(s: TipState | null) => void>(() => {});

export function TooltipProvider({ children }: { children: ReactNode }) {
  const [tip, setTip] = useState<TipState | null>(null);
  // Ekran chetidan chiqib ketmasin
  const flip = tip && tip.x > window.innerWidth - 260;
  return (
    <TipContext.Provider value={setTip}>
      {children}
      {tip && (
        <div
          className="tooltip"
          role="tooltip"
          style={{ left: flip ? undefined : tip.x + 14, right: flip ? window.innerWidth - tip.x + 14 : undefined, top: tip.y + 14 }}
        >
          {tip.content}
        </div>
      )}
    </TipContext.Provider>
  );
}

export function useTip() {
  const setTip = useContext(TipContext);
  return useCallback(
    (content: ReactNode) => ({
      tabIndex: 0,
      onPointerMove: (e: PointerEvent) => setTip({ content, x: e.clientX, y: e.clientY }),
      onPointerLeave: () => setTip(null),
      onFocus: (e: FocusEvent<Element>) => {
        const r = e.currentTarget.getBoundingClientRect();
        setTip({ content, x: r.left + r.width / 2, y: r.bottom });
      },
      onBlur: () => setTip(null),
    }),
    [setTip],
  );
}

/** Tooltip sarlavhasi (masalan, sana yoki hudud nomi). */
export function TipTitle({ children }: { children: ReactNode }) {
  return <div className="tip-title">{children}</div>;
}

/** Tooltip ichidagi qator: qiymat — asosiy (qalin), nom — ikkinchi darajali. */
export function TipRow({ value, label, color }: { value: ReactNode; label: ReactNode; color?: string }) {
  return (
    <div className="tip-row">
      {color && <span className="tip-key" style={{ background: color }} />}
      <strong>{value}</strong>
      <span className="muted">{label}</span>
    </div>
  );
}
