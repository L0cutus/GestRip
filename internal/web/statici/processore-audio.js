// Il processore dell'AudioWorklet del microfono (dettato), caricato da app.js con addModule: copia il canale
// (uno solo: il nodo mescola gli altri) a pezzi di 4096 campioni e li passa alla pagina; al messaggio «ferma» manda il
// pezzo a metà e poi null, e smette. È un file a sé dalla slice 200: con la Content-Security-Policy (script-src 'self')
// il modulo non può più nascere da un blob:. Il nome è PROCESSORE di app.js.
class Registratore extends AudioWorkletProcessor {
  constructor() {
    super()
    this.pezzo = new Float32Array(4096)
    this.n = 0
    this.finito = false
    this.port.onmessage = () => { this.manda(); this.port.postMessage(null); this.finito = true }
  }
  manda() {
    if (this.n === 0) return
    const p = this.pezzo.slice(0, this.n)
    this.port.postMessage(p, [p.buffer])
    this.n = 0
  }
  process(ingressi) {
    if (this.finito) return false
    const canale = ingressi[0] && ingressi[0][0]
    if (canale) for (let i = 0; i < canale.length; i++) {
      this.pezzo[this.n++] = canale[i]
      if (this.n === this.pezzo.length) this.manda()
    }
    return true
  }
}
registerProcessor("gestrip-registratore", Registratore)
