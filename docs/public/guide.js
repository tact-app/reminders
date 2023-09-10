for(const block of document.querySelectorAll(".article pre")){
 const button=document.createElement("button");button.type="button";button.className="copy-command";button.textContent="Copy";button.setAttribute("aria-label","Copy code example");
 button.addEventListener("click",async()=>{try{await navigator.clipboard.writeText(block.querySelector("code").textContent);button.textContent="Copied";setTimeout(()=>button.textContent="Copy",1800);}catch{button.textContent="Select to copy";const range=document.createRange();range.selectNodeContents(block.querySelector("code"));const sel=getSelection();sel.removeAllRanges();sel.addRange(range);}});
 block.append(button);
}
