(() => {
  const root = document.querySelector("[data-account]");
  if (!root) return;
  const de = document.documentElement.lang === "de";
  const text = (en, german) => de ? german : en;
  const find = name => root.querySelector(`[data-account-${name}]`);
  const message = value => { find("message").textContent = value; };
  let current, automatic = false;
  let canListInvitations = false;
  async function loadInvitations() {
    find("invitations").hidden = !canListInvitations;
    find("invitation-list").replaceChildren();
    if (!canListInvitations) return;
    const invitations = await api("/auth/invitations");
    for (const invite of invitations) {
      const row = document.createElement("li");
      row.textContent = invite.name + " · " + new Date(invite.expiresAt).toLocaleString(document.documentElement.lang);
      find("invitation-list").append(row);
    }
    if (!invitations.length) find("invitation-list").textContent = text("No active invitations.", "Keine aktiven Einladungen.");
  }
  async function api(path, body, method = body === undefined ? "GET" : "POST") {
    const response = await fetch(path, {
      method, credentials: "same-origin", cache: "no-store",
      headers: body === undefined ? {} : {"Content-Type": "application/json"},
      body: body === undefined ? undefined : JSON.stringify(body),
    });
    if (response.status === 401) {
      location.replace("/auth");
      throw Error(text("Please sign in again.", "Bitte erneut anmelden."));
    }
    const value = await response.json().catch(() => ({}));
    if (!response.ok) throw Error(value.error || text("Request failed.", "Anfrage fehlgeschlagen."));
    return value;
  }
  async function run(control, action) {
    control.disabled = true;
    message("");
    try { await action(); }
    catch (error) {
      message(error.name === "NotAllowedError"
        ? text("Passkey operation cancelled.", "Passkey-Vorgang abgebrochen.")
        : error.message);
    } finally { control.disabled = false; }
  }
  async function refresh() {
    // Hide privileged controls before rechecking the current session and role.
    find("admin").hidden = true;
    find("users").replaceChildren();
    const status = await api("/auth/status");
    if (!status.authenticated) { location.replace("/auth"); return; }
    current = await api("/auth/me");
    automatic = !!status.invitationsDisabled;
    canListInvitations = !automatic && !!status.canListInvitations;
    find("identity").textContent = `${current.name} · ${current.role}`;
    find("passkey").hidden = status.mode !== "passkey";
    if (current.role !== "admin") return;
    find("admin").hidden = false;
    find("invite").hidden = automatic;
    find("policy").hidden = !automatic;
    find("policy").textContent = text(
      "Access is managed by your identity provider. Removed users can enroll again if eligible.",
      "Der Identitätsanbieter steuert den Zugang. Berechtigte entfernte Benutzer können sich erneut registrieren.");
    const users = await api("/auth/users");
    find("users").replaceChildren(...users.map(user => {
      const row = document.createElement("li");
      row.className = "settings-preference";
      const label = document.createElement("span");
      label.textContent = user.name + (user.id === current.id ? text(" (you)", " (du)") : "");
      const role = document.createElement("select");
      role.setAttribute("aria-label", text("Role: ", "Rolle: ") + user.name);
      for (const name of ["member", "admin"]) {
        role.add(new Option(name === "admin" ? text("Administrator", "Administrator") : text("Member", "Mitglied"), name, false, name === user.role));
      }
      const save = document.createElement("button");
      save.type = "button";
      save.textContent = text("Save role", "Rolle speichern");
      save.disabled = true;
      role.onchange = () => { save.disabled = role.value === user.role; };
      const endpoint = "/auth/users/" + encodeURIComponent(user.id);
      save.onclick = () => run(save, async () => {
        if (!confirm(text("Change role for ", "Rolle ändern für ") + user.name + "?")) return;
        await api(endpoint + "/role", {role: role.value}, "PUT");
        await refresh();
      });
      row.append(label, role, save);
      if (user.id !== current.id) {
        const remove = document.createElement("button");
        remove.type = "button";
        remove.textContent = text("Remove", "Entfernen");
        remove.onclick = () => run(remove, async () => {
          if (!confirm(text("Remove ", "Entfernen: ") + user.name + "?" +
            (automatic ? text(" They may enroll again.", " Eine erneute Registrierung bleibt möglich.") : ""))) return;
          await api(endpoint, undefined, "DELETE");
          await refresh();
        });
        row.append(remove);
      }
      return row;
    }));
    await loadInvitations();
  }
  const decode = value => Uint8Array.from(atob(value.replace(/-/g, "+").replace(/_/g, "/")), c => c.charCodeAt(0));
  const encode = value => btoa(String.fromCharCode(...new Uint8Array(value))).replace(/\+/g, "-").replace(/\//g, "_").replace(/=/g, "");
  find("passkey").onclick = () => run(find("passkey"), async () => {
    const start = await api("/auth/passkeys/begin", {});
    const options = start.options.publicKey;
    options.challenge = decode(options.challenge);
    options.user.id = decode(options.user.id);
    for (const credential of options.excludeCredentials || []) credential.id = decode(credential.id);
    const credential = await navigator.credentials.create({publicKey: options});
    if (!credential) return;
    await api("/auth/passkeys/finish", {
      ceremonyId: start.ceremonyId,
      response: {
        id: credential.id, rawId: encode(credential.rawId), type: credential.type,
        response: {clientDataJSON: encode(credential.response.clientDataJSON), attestationObject: encode(credential.response.attestationObject)},
        clientExtensionResults: credential.getClientExtensionResults(),
      },
    });
    message(text("Passkey added.", "Passkey hinzugefügt."));
  });
  find("logout").onclick = () => run(find("logout"), async () => {
    await api("/auth/logout", {});
    // AuthKit's sign-in page also clears any legacy service workers and caches.
    location.replace("/auth?signedout=1");
  });
  find("retry").onclick = () => run(find("retry"), refresh);
  find("invite").onsubmit = event => {
    event.preventDefault();
    const form = event.currentTarget;
    run(form.querySelector("button"), async () => {
      find("invite-result").value = "";
      const invite = await api("/auth/invitations", {name: form.elements.name.value.trim(), days: form.elements.days.valueAsNumber});
      const url = new URL("/auth", location.origin);
      url.searchParams.set("invite", invite.code);
      find("invite-result").value = url.href;
      message(text("Copy and share this invitation privately.", "Einladung kopieren und vertraulich teilen."));
      await loadInvitations();
    });
  };
  run(find("retry"), refresh);
})();
