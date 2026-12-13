<script lang="ts" module>
  /** Data da versão dos termos (mostrada na página e no modal de cadastro). */
  export const TERMS_UPDATED = "13 de dezembro de 2026";
</script>

<script lang="ts">
  /**
   * Texto dos Termos de uso: a página /termos e o modal obrigatório do cadastro (/entrar) usam este mesmo
   * componente, então o que a pessoa aceita é exatamente o que está publicado.
   */
  let { level = 2, newTab = false }: { level?: 2 | 3; /** links abrem em outra aba (no modal, para não perder o formulário) */ newTab?: boolean } = $props();
  const h = $derived(`h${level}`);
  const la = $derived(newTab ? { target: "_blank", rel: "noopener noreferrer" } : {});
</script>

<div class="terms">
  <p>Ao usar o site, o app ou a API do MemoryCard.cloud, você concorda com estes termos e com os avisos abaixo.</p>

<svelte:element this={h}>1. O que o MemoryCard faz</svelte:element>
  <p>O MemoryCard.cloud oferece um aplicativo (launcher e instalador) e um catálogo que reúnem, num só lugar, ports, recompilações, emuladores, web ports e ferramentas que <strong>já são públicos</strong> no GitHub e em outros sites. O papel do MemoryCard é dar visibilidade a esses projetos e facilitar a instalação: ele aponta para os links oficiais, aplica configurações por aparelho e faz backup dos saves dos seus jogos. O app pode ser usado de graça; o backup na nuvem e a sincronização entre aparelhos fazem parte da assinatura.</p>

  <svelte:element this={h}>2. Projetos, ferramentas e links de terceiros</svelte:element>
  <p>Cada port, emulador, web port e ferramenta listado pertence aos seus autores e segue a licença do próprio projeto. O MemoryCard não é dono, não desenvolve e não responde por esses projetos, nem pelo conteúdo dos sites para onde os links levam. O download principal aponta para a release oficial; quando há um mirror do MemoryCard, ele é uma cópia idêntica da release pública, verificada por SHA-256 e usada só como reserva. Os web ports marcados “Jogar agora” são cópias de builds públicos servidas pelo nosso servidor.</p>

  <svelte:element this={h}>3. Jogos, ROMs, ISOs e BIOS</svelte:element>
  <p>O MemoryCard não vende nem distribui jogos, ROMs, ISOs, BIOS ou chaves de console. <strong>Obtenha suas ROMs, ISOs e BIOS de forma legal.</strong> O app apenas localiza esses arquivos no seu aparelho ou armazenamento e os coloca na pasta que cada port ou emulador espera.</p>

  <svelte:element this={h}>4. Isenção de responsabilidade</svelte:element>
  <p>O MemoryCard não se responsabiliza pelo mau uso do app, do site ou da API, nem pelo uso de qualquer projeto, ferramenta ou link listado. O uso de cada port, emulador, ferramenta e arquivo é de responsabilidade exclusiva de quem o usa, incluindo a origem dos arquivos de jogo e o respeito às licenças e às leis do seu país. Os projetos são oferecidos como estão, pelos seus autores, sem garantia de funcionamento, segurança ou disponibilidade.</p>

  <svelte:element this={h}>5. Sua conta</svelte:element>
  <p>Você é responsável pelos dados de acesso da sua conta e pelo que é feito com ela. Use um e-mail válido e uma senha que não usa em outros serviços.</p>

  <svelte:element this={h}>6. Assinatura e pagamento</svelte:element>
  <p>A assinatura é mensal ou anual, cobrada por PIX ou cartão pelo nosso parceiro de pagamentos, e renova automaticamente até ser cancelada. O espaço de nuvem de cada plano aparece na página de <a {...la} href="/planos/">planos</a>. Ao cancelar, o acesso continua até o fim do período pago, e seus saves continuam disponíveis para download na <a {...la} href="/conta/">sua conta</a>.</p>

  <svelte:element this={h}>7. Uso aceitável</svelte:element>
  <p>Não use o espaço na nuvem para guardar ou compartilhar conteúdo de terceiros sem autorização, malware ou qualquer coisa ilegal. Podemos suspender contas que violem estes termos.</p>

  <svelte:element this={h}>8. Disponibilidade e backups</svelte:element>
  <p>Fazemos o possível para manter o serviço no ar e os backups íntegros, mas ports e emuladores são software de terceiros, e o funcionamento depende do seu aparelho. Mantenha também uma cópia local dos saves importantes.</p>

  <svelte:element this={h}>9. Remoção de projetos e links</svelte:element>
  <p>Se você é autor ou detentor de direitos de algum projeto ou link listado e quer que ele saia do catálogo, escreva para <a href="mailto:contato@memorycard.cloud">contato@memorycard.cloud</a> e removemos.</p>

  <svelte:element this={h}>10. Contato</svelte:element>
  <p>Dúvidas sobre estes termos: <a href="mailto:contato@memorycard.cloud">contato@memorycard.cloud</a>.</p>
</div>

<style>
  .terms {
    display: grid;
    gap: var(--s-3);
  }
  .terms :global(h2),
  .terms :global(h3) {
    font-size: 20px;
    margin: var(--s-5) 0 0;
  }
  .terms p {
    color: var(--ink-2);
    margin: 0;
  }
  .terms :global(strong) {
    color: var(--ink);
  }
  .terms a {
    color: var(--ink);
  }
</style>
