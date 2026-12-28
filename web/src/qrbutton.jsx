import { useState } from "preact/hooks";

// A button and the QR code it shows. The code for it is only loaded when needed.
export function useQR(text) {
  const [open, setOpen] = useState(false);
  const [QR, setQR] = useState(null);
  const toggle = async () => {
    if (!QR) {
      try {
        const m = await import("./qr.jsx");
        setQR(() => m.default);
      } catch {
        return;
      }
    }
    setOpen(!open);
  };
  return [
    <button class="quiet-button" type="button" aria-expanded={open} onClick={toggle}>{open ? "Hide QR code" : "QR code"}</button>,
    open && QR && <QR text={text} />,
  ];
}
