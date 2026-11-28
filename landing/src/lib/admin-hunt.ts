/** Avisa o painel do robô caçador que uma busca começou em outro lugar (ex.: "Caçar agora" num pedido). */
import { writable } from "svelte/store";

export const huntKick = writable(0);
export const kickHunt = () => huntKick.update((n) => n + 1);
