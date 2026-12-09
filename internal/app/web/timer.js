const timer = document.querySelector(".timer");
const clock = timer.querySelector(".timer-count");
const timerForm = timer.querySelector(".timer-form");
const alarm = timer.querySelector(".timer-alarm");
const cancel = timer.querySelector(".timer-cancel");
const stop = timer.querySelector(".timer-stop");
const summary = timer.querySelector("summary");
const timerFields = [...timerForm.querySelectorAll("input[type=number]")];
const dismiss = timer.querySelector(".timer-dismiss");
const key = "myrecipes.timer.end";
const maxSeconds = 30 * 24 * 60 * 60;
let deadline = 0;
let alarmLoop;
const tones = new Set();
let audio;
let presetButton;

function storedDeadline() {
  try {
    const value = Number(localStorage.getItem(key));
    return Number.isFinite(value) && value > 0 ? value : 0;
  } catch {
    return 0;
  }
}

function setDeadline(value) {
  deadline = value;
  stopAlarm();
  try {
    if (value) localStorage.setItem(key, String(value));
    else localStorage.removeItem(key);
  } catch {
    // A browser can disable storage. The timer still works on this page.
  }
}

function unlockAudio() {
  const Audio = window.AudioContext || window.webkitAudioContext;
  if (!Audio) return;
  try {
    audio ??= new Audio();
    if (audio.state !== "running") audio.resume().catch(() => {});
  } catch {
    // The visual alarm still works when audio is unavailable.
  }
}

function soundAlarm() {
  if (audio?.state !== "running") return;
  for (const delay of [0, .28, .56]) {
    const start = audio.currentTime + delay;
    const tone = audio.createOscillator();
    const gain = audio.createGain();
    tones.add(tone);
    tone.onended = () => {
      tones.delete(tone);
      tone.disconnect();
      gain.disconnect();
    };
    tone.frequency.value = 660;
    gain.gain.setValueAtTime(.12, start);
    gain.gain.exponentialRampToValueAtTime(.001, start + .2);
    tone.connect(gain).connect(audio.destination);
    tone.start(start);
    tone.stop(start + .2);
  }
}

function stopAlarm() {
  clearInterval(alarmLoop);
  alarmLoop = undefined;
  for (const tone of tones) tone.stop();
  tones.clear();
}

function drawTimer() {
  const remaining = Math.max(0, Math.ceil((deadline - Date.now()) / 1000));
  const finished = Boolean(deadline) && remaining === 0;
  const hours = Math.floor(remaining / 3600);
  const minutes = Math.floor(remaining / 60) % 60;
  const seconds = remaining % 60;
  const pad = (value) => String(value).padStart(2, "0");
  clock.textContent = hours ? `${hours}:${pad(minutes)}:${pad(seconds)}` : `${pad(minutes)}:${pad(seconds)}`;
  clock.hidden = !deadline;
  timer.dataset.toolbarStatus = deadline ? clock.textContent : "";
  timer.dataset.toolbarPriority = deadline ? "100" : "10";
  timerForm.hidden = Boolean(deadline);
  stop.hidden = !remaining;
  dismiss.hidden = alarm.hidden = !finished;
  timer.toggleAttribute("data-finished", finished);
  if (finished && alarmLoop === undefined) {
    timer.open = true;
    soundAlarm();
    alarmLoop = setInterval(soundAlarm, 1500);
  }
}

function enableTimerButtons(root) {
  root.querySelectorAll("[data-timer-seconds]").forEach((button) => {
    if (button.querySelector(".duration-value")) button.previousElementSibling.hidden = true;
    button.hidden = false;
  });
}

deadline = storedDeadline();
timer.hidden = false;
enableTimerButtons(document);
drawTimer();
setInterval(drawTimer, 500);
document.addEventListener("visibilitychange", drawTimer);
window.addEventListener("storage", (event) => {
  if (event.key === key) {
    deadline = storedDeadline();
    stopAlarm();
    drawTimer();
  }
});

timerForm.addEventListener("submit", (event) => {
  event.preventDefault();
  if (deadline) return;
  const fields = timerForm.elements;
  const total = fields.hours.valueAsNumber * 3600 + fields.minutes.valueAsNumber * 60 + fields.seconds.valueAsNumber;
  if (!(total >= 1 && total <= maxSeconds)) return;
  unlockAudio();
  setDeadline(Date.now() + total * 1000);
  presetButton = undefined;
  timer.open = false;
  summary.focus();
  drawTimer();
});
cancel.addEventListener("click", () => {
  timerForm.reset();
  timer.open = false;
  (presetButton?.isConnected ? presetButton : summary).focus();
  presetButton = undefined;
});

for (const button of [stop, dismiss]) {
  button.addEventListener("click", () => {
    setDeadline(0);
    timer.open = false;
    timerForm.reset();
    summary.focus();
    drawTimer();
  });
}
document.addEventListener("click", (event) => {
  if (deadline) unlockAudio();
  const button = event.target.closest("[data-timer-seconds]");
  if (!button) return;
  timer.open = true;
  drawTimer();
  if (deadline) {
    (dismiss.hidden ? stop : dismiss).focus();
    return;
  }
  presetButton = button;
  const seconds = Number(button.dataset.timerSeconds);
  timerForm.elements.hours.value = Math.floor(seconds / 3600);
  timerForm.elements.minutes.value = Math.floor(seconds / 60) % 60;
  timerForm.elements.seconds.value = seconds % 60;
  timerForm.querySelector("button").focus();
});
document.addEventListener("keydown", (event) => {
  if (event.defaultPrevented || event.isComposing || !timer.closest("#cook") ||
      event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return;
  const key = event.key.toLowerCase();
  const target = event.target;
  const editable = target.closest("input, textarea, select, [contenteditable]");
  if (editable && !timerFields.includes(editable)) return;

  if (key === "t") {
    event.preventDefault();
    if (event.repeat) return;
    timer.open = !timer.open;
    if (!timer.open) summary.focus();
    else if (!timerForm.hidden) timerForm.elements.minutes.focus();
    else (dismiss.hidden ? stop : dismiss).focus();
    return;
  }
  if (!timer.open) return;
  if (key === "x") {
    event.preventDefault();
    if (!event.repeat) (timerForm.hidden ? (dismiss.hidden ? stop : dismiss) : cancel).click();
    return;
  }
  if (timerForm.hidden) return;

  if (key === "enter" && (!target.closest("button, a") || timerFields.includes(target))) {
    event.preventDefault();
    if (!event.repeat) timerForm.requestSubmit();
    return;
  }

  const current = timerFields.indexOf(target);
  if (!["arrowleft", "arrowright", "arrowup", "arrowdown"].includes(key)) return;
  event.preventDefault();
  if (current < 0) {
    timerForm.elements.minutes.focus();
    if (key === "arrowup") timerForm.elements.minutes.stepUp();
    if (key === "arrowdown") timerForm.elements.minutes.stepDown();
  } else if (key === "arrowleft" || key === "arrowright") {
    const next = current + (key === "arrowleft" ? -1 : 1);
    timerFields[Math.max(0, Math.min(timerFields.length - 1, next))].focus();
  } else if (key === "arrowup") {
    timerFields[current].stepUp();
  } else {
    timerFields[current].stepDown();
  }
});
document.addEventListener("recipesupdated", () => enableTimerButtons(document));
