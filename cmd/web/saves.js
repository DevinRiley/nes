// Keeps games' saves in the browser, in IndexedDB, by a key for each game.
// The emulator calls saves.load and saves.store, so it's on globalThis,
// where Go's syscall/js can reach it.

globalThis.saves = (() => {
  let opening;

  function open() {
    opening ??= new Promise((resolve, reject) => {
      const request = indexedDB.open("nes-saves", 1);
      request.onupgradeneeded = () => request.result.createObjectStore("saves");
      request.onsuccess = () => resolve(request.result);
      request.onerror = () => reject(request.error);
    });
    return opening;
  }

  // runs a request on the saves, in a transaction
  async function run(mode, makeRequest) {
    const db = await open();
    return new Promise((resolve, reject) => {
      const request = makeRequest(db.transaction("saves", mode).objectStore("saves"));
      request.onsuccess = () => resolve(request.result);
      request.onerror = () => reject(request.error);
    });
  }

  return {
    // a game's save, as a Uint8Array, or null if it hasn't saved
    async load(key) {
      const data = await run("readonly", (store) => store.get(key));
      return data ? new Uint8Array(data) : null;
    },
    store(key, data) {
      return run("readwrite", (store) => store.put(data.slice(), key));
    },
  };
})();
