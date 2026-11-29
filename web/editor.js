(() => {
  let lifecycle;
  function init() {
    lifecycle?.abort();
    lifecycle = new AbortController();
    const {signal} = lifecycle;
    if (!document.querySelector(".link-import")) return;
    for (const button of document.querySelectorAll("[data-group-field]")) {
      const field = document.getElementById(button.dataset.groupField);
      button.hidden = false;
      button.addEventListener("click", () => {
        const value = field.value;
        const cursor = field.selectionStart;
        const start = cursor === 0 ? 0 : value.lastIndexOf("\n", cursor - 1) + 1;
        const next = value.indexOf("\n", cursor);
        const end = next === -1 ? value.length : next;
        const line = value.slice(start, end);
        const heading = /^\s*#{1,6}(?:[ \t]+|$)/;
        const replacement = heading.test(line) ? line.replace(heading, "") : "## " + line.trimStart();
        field.setRangeText(replacement, start, end, "end");
        field.focus();
      });
    }

    for (const photoEditor of document.querySelectorAll(".photo-editor")) {
      const drop = photoEditor.querySelector(".photo-drop");
      const input = drop.querySelector("input");
      const preview = photoEditor.querySelector("img");
      const omit = photoEditor.querySelector("[name=omit_photo]");
      const websiteURL = preview.getAttribute("src");
      let objectURL;
      signal.addEventListener("abort", () => {
        if (objectURL) URL.revokeObjectURL(objectURL);
      });

      function showPhoto() {
        if (objectURL) URL.revokeObjectURL(objectURL);
        objectURL = input.files.length ? URL.createObjectURL(input.files[0]) : undefined;
        const url = objectURL || (!omit?.checked ? websiteURL : null);
        preview.hidden = !url;
        if (url) preview.src = url;
        else preview.removeAttribute("src");
      }

      input.addEventListener("change", showPhoto);
      omit?.addEventListener("change", showPhoto);
      drop.addEventListener("dragover", (event) => {
        if (!event.dataTransfer.types.includes("Files")) return;
        event.preventDefault();
        drop.dataset.dragging = "";
      });
      drop.addEventListener("dragleave", (event) => {
        if (!drop.contains(event.relatedTarget)) delete drop.dataset.dragging;
      });
      drop.addEventListener("drop", (event) => {
        event.preventDefault();
        delete drop.dataset.dragging;
        const [file] = event.dataTransfer.files;
        if (!file) return;
        const selection = new DataTransfer();
        selection.items.add(file);
        input.files = selection.files;
        showPhoto();
      });
    }
  }
  init();
  document.addEventListener("appview", init);
})();
