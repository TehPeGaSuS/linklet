import { useState } from "preact/hooks";
import { prepare } from "./captcha.js";

// Ticking the box starts the work, see captcha.js.
export function RobotCheck({ checked, error, onChange }) {
  const [state, setState] = useState("");
  const change = async (e) => {
    const on = e.target.checked;
    onChange(on);
    if (!on) return setState("");
    setState("Checking");
    try {
      await prepare();
      setState("Done");
    } catch (err) {
      setState(err.error);
      onChange(false);
    }
  };
  return (
    <div class="robot">
      <label>
        <input id="robot" type="checkbox" checked={checked} onChange={change} aria-describedby="robot-error" />
        I'm not a robot
      </label>
      <span class="robot-state" role="status">{state}</span>
      <p id="robot-error" class="error" role="alert">{error}</p>
    </div>
  );
}
