const link = document.getElementById("link");
const copy = document.getElementById("copy");
const hint = document.getElementById("hint");

link.addEventListener("click", () => link.select());
if (navigator.clipboard?.writeText) {
  let reset;
  function resetButton() {
    copy.textContent = "Copy link";
    copy.classList.remove("copied");
  }
  copy.hidden = false;
  copy.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(link.value);
      copy.textContent = "Copied";
      copy.classList.add("copied");
      hint.textContent = "Link copied. It's only shown once.";
      clearTimeout(reset);
      reset = setTimeout(resetButton, 1800);
    } catch {
      resetButton();
      link.select();
      hint.textContent = "Copy the selected link manually. It's only shown once.";
    }
  });
}
