// Cookbook persistence belongs to the application, not the shared list control.
document.addEventListener("ui:reorder", event => {
  if (event.target.id !== "cookbook-list") return;
  event.detail.respondWith((async () => {
    const response = await fetch("/cookbooks", {
      method: "POST",
      headers: {"Accept": "application/json"},
      body: new URLSearchParams({action: "reorder", order: event.detail.ids.join(",")})
    });
    if (!response.ok) throw new Error("Could not save cookbook order");
  })());
});
