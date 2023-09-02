// Resolve the stored theme before the first paint. "system" follows the OS.
(() => {
  const root = document.documentElement;
  const media = matchMedia("(prefers-color-scheme: dark)");
  let choice = "system";
  try {
    choice = localStorage.getItem("tact-theme") || "system";
  } catch {
    /* Storage may be unavailable. */
  }
  function apply(next) {
    choice = ["light", "dark"].includes(next) ? next : "system";
    root.dataset.themeChoice = choice;
    root.dataset.theme = choice === "system" ? (media.matches ? "dark" : "light") : choice;
  }
  apply(choice);
  media.addEventListener("change", () => apply(choice));
  window.tactTheme = {
    get: () => choice,
    set(next) {
      apply(next);
      try {
        localStorage.setItem("tact-theme", choice);
      } catch {
        /* The choice lasts for this page. */
      }
    },
  };
})();
