import Image from 'next/image';
import Link from 'next/link';

export default function Home() {
  return (
    <main className="foundation">
      <section className="foundation-panel" aria-labelledby="foundation-title">
        <div className="foundation-brand">
          <Image src="/refline-mark.svg" alt="" width={48} height={48} priority />
          <h1 id="foundation-title">Refline</h1>
        </div>
        <p className="foundation-description">Developer workspace foundation</p>
        <div className="foundation-links">
          <Link href="/login" prefetch={false}>Sign in</Link>
          <Link href="/api/v1/health/live" prefetch={false}>API liveness</Link>
          <Link href="/api/v1/health/ready" prefetch={false}>Database readiness</Link>
        </div>
      </section>
    </main>
  );
}
