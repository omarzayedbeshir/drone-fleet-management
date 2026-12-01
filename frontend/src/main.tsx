import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { App } from './App';
import { applyLanguage } from './locales';
import './styles.css';

applyLanguage();
createRoot(document.getElementById('root')!).render(<StrictMode><App /></StrictMode>);
