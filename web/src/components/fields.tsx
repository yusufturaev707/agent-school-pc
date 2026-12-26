import { useEffect, useId, useMemo, useRef, useState, type ChangeEvent, type HTMLAttributes, type KeyboardEvent, type ReactNode, type Ref } from "react";
import { foldName } from "../lib/text";
import { Ic, type IconName } from "./Icon";

/*
 * Material Design 3 maydonlari ("outlined" ko'rinish): suzuvchi yorliq, oldida ikonka, ostida izoh yoki xato.
 *
 *   TextField    — oddiy matn;
 *   SuggestField — matn + takliflar menyusi (istalgan matnni yozish mumkin, taklif majburiy emas);
 *   SelectField  — ro'yxatdan tanlash, yozib qidirish bilan (faqat ro'yxatdagisini tanlab bo'ladi).
 *
 * Klaviatura: ↑ ↓ — ro'yxatda yurish, Enter — tanlash, Esc — menyuni yopish (oyna yopilib ketmaydi).
 */

interface FieldProps {
  label: string;
  icon?: IconName;
  hint?: ReactNode;
  error?: string | null;
  required?: boolean;
  /** O'zgartirib bo'lmaydi (qulf belgisi bilan ko'rinadi) */
  locked?: boolean;
  mono?: boolean;
  /** Berilsa — belgilar hisoblagichi */
  max?: number;
  placeholder?: string;
  trailing?: ReactNode;
  autoFocus?: boolean;
  inputRef?: Ref<HTMLInputElement>;
}

/** Maydonning umumiy qobig'i. Yorliq bo'sh joydan yuqoriga CSS orqali ko'tariladi (:placeholder-shown). */
function Frame(
  props: FieldProps & {
    value: string;
    onText: (v: string) => void;
    onBlur?: () => void;
    input?: HTMLAttributes<HTMLInputElement>;
    /** Tanlov maydoni: yorliq doim tepada turadi (ichida tanlangan qiymat xira ko'rinayotganda) */
    float?: boolean;
    menu?: ReactNode;
  },
) {
  const { label, icon, hint, error, required, locked, mono, max, placeholder, trailing, autoFocus, inputRef, value, onText, onBlur, input, float, menu } = props;
  const id = useId();
  const cls = ["tf", icon ? "tf--icon" : "", error ? "tf--error" : "", locked ? "tf--locked" : "", float ? "tf--float" : ""].filter(Boolean).join(" ");
  const sub = error || hint;
  return (
    <div className={cls}>
      <div className="tf__box">
        {icon && <Ic name={icon} className="tf__lead" />}
        <input
          {...input}
          id={id}
          ref={inputRef}
          type="text"
          className={mono ? "tf__input tf__input--mono" : "tf__input"}
          value={value}
          onChange={(e: ChangeEvent<HTMLInputElement>) => onText(e.target.value)}
          onBlur={onBlur}
          placeholder={placeholder || " "}
          maxLength={max}
          readOnly={locked}
          autoFocus={autoFocus}
          autoComplete="off"
          spellCheck={false}
          aria-required={required}
          aria-invalid={!!error}
          aria-describedby={sub ? `${id}-sub` : undefined}
        />
        <label htmlFor={id} className="tf__label">
          {label}
          {required && <span aria-hidden="true"> *</span>}
        </label>
        <div className="tf__trail">{locked ? <Ic name="lock" size="s" /> : trailing}</div>
        {menu}
      </div>
      {(sub || max) && (
        <div className="tf__sub">
          <span id={`${id}-sub`} role={error ? "alert" : undefined}>
            {error && <Ic name="alert" size="xs" />}
            {sub}
          </span>
          {max && value.length > max * 0.75 && (
            <span className="tf__count">
              {value.length}/{max}
            </span>
          )}
        </div>
      )}
    </div>
  );
}

export function TextField({ onChange, ...p }: FieldProps & { value: string; onChange: (v: string) => void; onBlur?: () => void; input?: HTMLAttributes<HTMLInputElement> }) {
  return <Frame {...p} onText={onChange} />;
}

// ---------------------------------------------------------------- menyu

export interface Option {
  id: string;
  label: string;
  /** Ikkinchi qator yoki o'ngdagi izoh (masalan, kod) */
  sub?: string;
}

/**
 * Menyu holati va klaviatura — SuggestField va SelectField uchun umumiy.
 * `first` — ↑ ↓ bosilmagan bo'lsa ham birinchi qator tayyor turadi: yozib, darhol Enter bilan tanlash uchun.
 */
function useMenu(options: Option[], onPick: (o: Option) => void, { selected, first }: { selected?: string; first?: boolean } = {}) {
  const listId = useId();
  const [open, setOpen] = useState(false);
  const [moved, setActive] = useState(-1); // -1 — foydalanuvchi hali qator tanlamagan
  const active = moved < 0 && first ? 0 : moved;
  const box = useRef<HTMLUListElement>(null);
  const visible = open && options.length > 0;

  // Belgilangan qator (yoki menyuning o'zi) ko'rinib tursin
  useEffect(() => {
    if (!visible) return;
    const el = active >= 0 ? box.current?.children[active] : box.current;
    el?.scrollIntoView({ block: "nearest" });
  }, [visible, active]);

  const show = (from = -1) => {
    setOpen(true);
    setActive(from);
  };
  const hide = () => {
    setOpen(false);
    setActive(-1);
  };
  const pick = (o: Option) => {
    hide();
    onPick(o);
  };

  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key === "ArrowDown" || e.key === "ArrowUp") {
      if (!options.length) return;
      e.preventDefault();
      const step = e.key === "ArrowDown" ? 1 : -1;
      if (!visible) show(Math.max(0, options.findIndex((o) => o.id === selected)));
      else setActive(active < 0 && step < 0 ? options.length - 1 : (active + step + options.length) % options.length);
    } else if (e.key === "Enter" && visible && active >= 0 && options[active]) {
      e.preventDefault(); // forma yuborilmasin — faqat tanlanadi
      pick(options[active]);
    } else if (e.key === "Escape" && visible) {
      e.stopPropagation(); // faqat menyu yopiladi, oyna emas
      hide();
    }
  };

  const aria = {
    role: "combobox",
    "aria-expanded": visible,
    "aria-controls": listId,
    "aria-autocomplete": "list" as const,
    "aria-activedescendant": visible && active >= 0 ? `${listId}-${active}` : undefined,
    onKeyDown,
  };

  const menu = visible && (
    <ul className="tf-menu" id={listId} role="listbox" ref={box} onMouseDown={(e) => e.preventDefault() /* fokus maydonda qolsin */}>
      {options.map((o, i) => (
        <li
          key={o.id}
          id={`${listId}-${i}`}
          role="option"
          aria-selected={o.id === selected}
          className={i === active ? "is-active" : undefined}
          onMouseMove={() => i !== active && setActive(i)}
          onClick={() => pick(o)}
        >
          <span>{o.label}</span>
          {o.id === selected ? <Ic name="check" size="s" /> : o.sub && <small>{o.sub}</small>}
        </li>
      ))}
    </ul>
  );
  return { visible, show, hide, aria, menu };
}

/** So'z boshidan mos kelganlari — yuqorida */
function search(options: Option[], text: string): Option[] {
  const t = foldName(text);
  if (!t) return options;
  const rank = (o: Option) => (foldName(o.label).startsWith(t) ? 0 : foldName(o.label).includes(t) || o.sub?.toLowerCase().startsWith(t) ? 1 : 2);
  return options
    .map((o) => ({ o, r: rank(o) }))
    .filter((x) => x.r < 2)
    .sort((a, b) => a.r - b.r)
    .map((x) => x.o);
}

const Arrow = ({ open, onClick, label }: { open: boolean; onClick: () => void; label: string }) => (
  <button type="button" tabIndex={-1} className={open ? "tf__btn is-open" : "tf__btn"} aria-label={label} onMouseDown={(e) => e.preventDefault()} onClick={onClick}>
    <Ic name="chevronDown" size="s" />
  </button>
);

/** Matn maydoni + takliflar. `options` — matnga qarab o'zi saralanadi; `raw` — saralamasdan ko'rsatish. */
export function SuggestField({
  options,
  raw,
  onChange,
  onPick,
  onBlur,
  ...p
}: FieldProps & { value: string; options: Option[]; raw?: boolean; onChange: (v: string) => void; onPick: (o: Option) => void; onBlur?: () => void }) {
  const ref = useRef<HTMLInputElement | null>(null);
  const found = useMemo(() => (raw ? options : search(options, p.value)).filter((o) => o.label !== p.value), [options, raw, p.value]);
  // Yozilgan matn taklifning o'zi bo'lsa — Enter formani yuboradi, aks holda birinchi taklifni tanlaydi
  const exact = options.some((o) => foldName(o.label) === foldName(p.value));
  const m = useMenu(found, onPick, { first: p.value !== "" && !exact });
  const toggle = () => {
    ref.current?.focus();
    if (m.visible) m.hide();
    else m.show();
  };
  return (
    <Frame
      {...p}
      inputRef={(el) => {
        ref.current = el;
        if (typeof p.inputRef === "function") p.inputRef(el);
        else if (p.inputRef) p.inputRef.current = el;
      }}
      onText={(v) => {
        onChange(v);
        m.show();
      }}
      onBlur={() => {
        m.hide();
        onBlur?.();
      }}
      input={{ ...m.aria, onClick: () => m.show() }}
      trailing={found.length > 0 ? <Arrow open={m.visible} onClick={toggle} label="Takliflar" /> : p.trailing}
      menu={m.menu}
    />
  );
}

/** Ro'yxatdan tanlash: bosilsa — hammasi, yozilsa — qidiradi. */
export function SelectField({
  options,
  value,
  onChange,
  onBlur,
  loading,
  ...p
}: FieldProps & { value: string | null; options: Option[]; loading?: boolean; onChange: (id: string) => void; onBlur?: () => void }) {
  const ref = useRef<HTMLInputElement | null>(null);
  const [query, setQuery] = useState<string | null>(null); // null — qidirilmayapti, tanlangan nom ko'rinadi
  const current = options.find((o) => o.id === value);
  const found = useMemo(() => (query ? search(options, query) : options), [options, query]);
  const m = useMenu(
    found,
    (o) => {
      setQuery(null);
      onChange(o.id);
    },
    { selected: value ?? undefined, first: !!query },
  );
  const openAll = () => {
    if (p.locked || m.visible) return;
    setQuery("");
    m.show(options.findIndex((o) => o.id === value));
  };
  const nothing = query !== null && query !== "" && found.length === 0;
  return (
    <Frame
      {...p}
      float={!!current}
      placeholder={query !== null ? (current?.label ?? "Yozib qidiring…") : loading ? "Yuklanmoqda…" : undefined}
      error={nothing ? "Bunday nom ro'yxatda yo'q" : p.error}
      inputRef={(el) => {
        ref.current = el;
        if (typeof p.inputRef === "function") p.inputRef(el);
        else if (p.inputRef) p.inputRef.current = el;
      }}
      value={query ?? current?.label ?? ""}
      onText={(v) => {
        setQuery(v);
        m.show();
      }}
      onBlur={() => {
        m.hide();
        setQuery(null);
        onBlur?.();
      }}
      input={{ ...m.aria, onClick: openAll, onFocus: (e) => e.currentTarget.select() /* Tab bilan kelib yozilsa, eski nom almashadi */ }}
      trailing={
        <Arrow
          open={m.visible}
          label="Ro'yxatni ochish"
          onClick={() => {
            ref.current?.focus();
            if (m.visible) {
              m.hide();
              setQuery(null);
            } else openAll();
          }}
        />
      }
      menu={m.menu}
    />
  );
}
