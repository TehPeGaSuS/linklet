import qrcode from "qrcode-generator";
import { useMemo } from "preact/hooks";

const INK = "#0d3b2e";
const QUIET = 4; // the empty border scanners need, in squares

function save(blob, name) {
  const a = document.createElement("a");
  a.href = URL.createObjectURL(blob);
  a.download = name;
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 10_000);
}

export default function QR({ text }) {
  const { size, path, dark } = useMemo(() => {
    const code = qrcode(0, "M");
    code.addData(text);
    code.make();
    const n = code.getModuleCount();
    let path = "";
    for (let y = 0; y < n; y++) {
      for (let x = 0; x < n; x++) if (code.isDark(y, x)) path += `M${x + QUIET} ${y + QUIET}h1v1h-1z`;
    }
    return { size: n + 2 * QUIET, path, dark: (x, y) => code.isDark(y, x) };
  }, [text]);
  const file = `qr-${text.split("/").pop()}`;

  const saveSVG = () => save(new Blob([
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${size} ${size}" shape-rendering="crispEdges"><path fill="#fff" d="M0 0h${size}v${size}H0z"/><path fill="${INK}" d="${path}"/></svg>`,
  ], { type: "image/svg+xml" }), `${file}.svg`);
  const savePNG = () => {
    const scale = Math.ceil(1024 / size);
    const canvas = document.createElement("canvas");
    canvas.width = canvas.height = size * scale;
    const draw = canvas.getContext("2d");
    draw.fillStyle = "#fff";
    draw.fillRect(0, 0, canvas.width, canvas.height);
    draw.fillStyle = INK;
    const n = size - 2 * QUIET;
    for (let y = 0; y < n; y++) {
      for (let x = 0; x < n; x++) if (dark(x, y)) draw.fillRect((x + QUIET) * scale, (y + QUIET) * scale, scale, scale);
    }
    canvas.toBlob((blob) => save(blob, `${file}.png`), "image/png");
  };

  return (
    <div class="qr">
      <svg viewBox={`0 0 ${size} ${size}`} shape-rendering="crispEdges" role="img" aria-label={`QR code for ${text}`}>
        <path fill="#fff" d={`M0 0h${size}v${size}H0z`} />
        <path fill={INK} d={path} />
      </svg>
      <div>
        <button class="quiet-button" type="button" onClick={savePNG}>Download as PNG</button>
        <button class="quiet-button" type="button" onClick={saveSVG}>Download as SVG</button>
      </div>
    </div>
  );
}
