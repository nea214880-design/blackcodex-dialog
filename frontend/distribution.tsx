import React from 'react';
import './distribution.css';

// Windows artifacts are separate unsigned release candidates, not web downloads.
export function DesktopDistribution(){
 if(window.dialogDesktop)return null;
 return <div className="dialog-distribution" aria-label="Приложение Windows">
   <a href="blackcodex-dialog://open" referrerPolicy="no-referrer">Открыть в приложении</a>
   {/* Download is not published: the Windows candidate is unsigned and has no distribution authorization. */}
 </div>;
}
