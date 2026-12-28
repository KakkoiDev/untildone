find "$1" -type f -exec cksum {} + | sort -k1,2 -k3 | awk '{k=$1" "$2; if(k==p){l=l" "$3;n++}else{if(n>1)print l;l=$3;n=1;p=k}} END{if(n>1)print l}'
