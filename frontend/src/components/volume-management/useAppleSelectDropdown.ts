import { useState, useEffect, useRef } from 'react';

type AppleSelectPlacement = 'top' | 'bottom';

interface AppleSelectDropdownPosition {
  top: number;
  left: number;
  width: number;
  maxHeight: number;
  placement: AppleSelectPlacement;
}

const APPLE_SELECT_GAP = 8;
const APPLE_SELECT_MAX_HEIGHT = 280;
const APPLE_SELECT_MIN_HEIGHT = 160;
const APPLE_SELECT_VIEWPORT_PADDING = 16;

const DEFAULT_APPLE_SELECT_POSITION: AppleSelectDropdownPosition = {
  top: 0,
  left: 0,
  width: 0,
  maxHeight: APPLE_SELECT_MAX_HEIGHT,
  placement: 'bottom'
};

export const getAppleSelectDropdownPosition = (
  triggerElement: HTMLDivElement | null,
  dropdownElement?: HTMLDivElement | null
): AppleSelectDropdownPosition => {
  if (!triggerElement) {
    return DEFAULT_APPLE_SELECT_POSITION;
  }

  const rect = triggerElement.getBoundingClientRect();
  const viewportWidth = window.innerWidth;
  const viewportHeight = window.innerHeight;
  const dropdownHeight = dropdownElement?.offsetHeight || APPLE_SELECT_MAX_HEIGHT;
  const availableBelow = Math.max(
    viewportHeight - rect.bottom - APPLE_SELECT_GAP - APPLE_SELECT_VIEWPORT_PADDING,
    0
  );
  const availableAbove = Math.max(
    rect.top - APPLE_SELECT_GAP - APPLE_SELECT_VIEWPORT_PADDING,
    0
  );
  const shouldOpenTop =
    availableBelow < Math.min(dropdownHeight, APPLE_SELECT_MIN_HEIGHT) &&
    availableAbove > availableBelow;
  const preferredSpace = shouldOpenTop ? availableAbove : availableBelow;
  const maxHeight = Math.min(
    APPLE_SELECT_MAX_HEIGHT,
    Math.max(preferredSpace, Math.min(dropdownHeight, APPLE_SELECT_MIN_HEIGHT))
  );
  const visibleHeight = Math.min(dropdownHeight, maxHeight);
  const width = Math.min(rect.width, viewportWidth - APPLE_SELECT_VIEWPORT_PADDING * 2);
  const left = Math.min(
    Math.max(rect.left, APPLE_SELECT_VIEWPORT_PADDING),
    viewportWidth - APPLE_SELECT_VIEWPORT_PADDING - width
  );
  let top = shouldOpenTop
    ? rect.top - APPLE_SELECT_GAP - visibleHeight
    : rect.bottom + APPLE_SELECT_GAP;

  top = Math.min(
    Math.max(top, APPLE_SELECT_VIEWPORT_PADDING),
    viewportHeight - APPLE_SELECT_VIEWPORT_PADDING - visibleHeight
  );

  return {
    top,
    left,
    width,
    maxHeight,
    placement: shouldOpenTop ? 'top' : 'bottom'
  };
};

// Shared lifecycle only; each selector keeps its own content and toggle rules.
export const useAppleSelectDropdown = () => {
  const [isOpen, setIsOpen] = useState(false);
  const [position, setPosition] = useState<AppleSelectDropdownPosition>(DEFAULT_APPLE_SELECT_POSITION);
  const triggerRef = useRef<HTMLDivElement>(null);
  const dropdownRef = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!isOpen) {
      return;
    }

    let rafId = 0;

    const updatePosition = () => {
      setPosition(getAppleSelectDropdownPosition(triggerRef.current, dropdownRef.current));
    };

    const scheduleUpdate = () => {
      window.cancelAnimationFrame(rafId);
      rafId = window.requestAnimationFrame(updatePosition);
    };

    scheduleUpdate();
    window.addEventListener('resize', scheduleUpdate);
    window.addEventListener('scroll', scheduleUpdate, true);

    const handleClickOutside = (e: MouseEvent) => {
      if (
        triggerRef.current && 
        !triggerRef.current.contains(e.target as Node) &&
        dropdownRef.current &&
        !dropdownRef.current.contains(e.target as Node)
      ) {
        setIsOpen(false);
      }
    };

    document.addEventListener('mousedown', handleClickOutside);

    return () => {
      window.cancelAnimationFrame(rafId);
      window.removeEventListener('resize', scheduleUpdate);
      window.removeEventListener('scroll', scheduleUpdate, true);
      document.removeEventListener('mousedown', handleClickOutside);
    };
  }, [isOpen]);

  return { isOpen, setIsOpen, position, setPosition, triggerRef, dropdownRef };
};
