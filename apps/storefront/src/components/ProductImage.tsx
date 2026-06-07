import { useEffect, useState, type ImgHTMLAttributes } from "react";

const FALLBACK_IMAGE = "/product-placeholder.svg";

type ProductImageProps = Omit<ImgHTMLAttributes<HTMLImageElement>, "src"> & {
  src?: string | null;
};

export function ProductImage({ src, onError, ...props }: ProductImageProps) {
  const [currentSrc, setCurrentSrc] = useState(src || FALLBACK_IMAGE);

  useEffect(() => {
    setCurrentSrc(src || FALLBACK_IMAGE);
  }, [src]);

  return (
    <img
      {...props}
      src={currentSrc}
      onError={(event) => {
        if (currentSrc !== FALLBACK_IMAGE) {
          setCurrentSrc(FALLBACK_IMAGE);
        }
        onError?.(event);
      }}
    />
  );
}
