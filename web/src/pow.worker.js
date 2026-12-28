import { solve } from "./pow.js";

onmessage = ({ data }) => postMessage(solve(data.salt, data.hash, data.max));
