import Link from 'next/link';
import './globals.css';

const navItems = [
  ['Home', '/'],
  ['Intro', '/intro'],
  ['Use Cases', '/use-cases'],
  ['Quickstart', '/quickstart'],
  ['First-Time Setup', '/first-time-setup'],
  ['API & CLI', '/api-cli'],
  ['SDK Examples', '/sdk-examples'],
  ['Supported/Not', '/support-matrix'],
];

export const metadata = {
  title: 'TestForge Docs',
  description: 'Documentation for TestForge API payload generation tool',
};

export default function RootLayout({ children }) {
  return (
    <html lang="en">
      <body>
        <div className="container">
          <header className="header">
            <h1 className="title">TestForge Documentation</h1>
            <p className="subtitle">Deterministic, schema-driven API payload generation for test automation.</p>
            <nav className="nav">
              {navItems.map(([label, href]) => (
                <Link href={href} key={href}>{label}</Link>
              ))}
            </nav>
          </header>
          {children}
        </div>
      </body>
    </html>
  );
}
