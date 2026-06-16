import { useEffect } from 'react';
import GlobeView from './components/GlobeView';
import Sidebar from './components/Sidebar';
import Header from './components/Header';
import StatsPanel from './components/StatsPanel';
import { useAegisStore } from './store/aegisStore';

function App() {
  const connect = useAegisStore((s) => s.connect);
  const disconnect = useAegisStore((s) => s.disconnect);

  useEffect(() => {
    connect();
    return () => disconnect();
  }, [connect, disconnect]);

  return (
    <div className="flex flex-col h-screen w-screen overflow-hidden bg-zinc-950 text-zinc-100 font-sans selection:bg-cyan-500/30">
      <Header />
      
      <div className="flex flex-1 overflow-hidden relative">
        <Sidebar />
        
        <main className="flex-1 relative overflow-hidden bg-[#020205]">
          <GlobeView />
          <StatsPanel />
        </main>
      </div>
    </div>
  );
}

export default App;
