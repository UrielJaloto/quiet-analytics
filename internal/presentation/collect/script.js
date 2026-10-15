(function(){var s=document.currentScript,d=s.getAttribute("data-domain"),e=new URL(s.src).origin+"/api/event",l=location;
function t(n){if(/^(localhost|127\.0\.0\.1)$/.test(l.hostname)||l.protocol==="file:")return;
var b=JSON.stringify({d:d,n:n||"pageview",u:l.href,r:document.referrer,w:screen.width});
if(!navigator.sendBeacon(e,b))fetch(e,{method:"POST",body:b,keepalive:true});}
var p=history.pushState;history.pushState=function(){p.apply(this,arguments);t();};
addEventListener("popstate",function(){t();});window.quiet=function(n){t(n);};t();})();
