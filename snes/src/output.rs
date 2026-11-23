//! What the console makes, rather than what it is: its picture and sound.
//! Saving the console's state leaves these out, since they're results, not
//! state: the next frame makes them again. Leaving them out keeps saved
//! states small, which netplay saves every frame, and means loading one
//! doesn't change the picture being shown.

use std::ops::{Deref, DerefMut};

/// A console's output, which cloning, as saving a state does, leaves
/// empty.
#[derive(Default)]
pub struct Output<T>(pub T);

impl<T: Default> Clone for Output<T> {
    fn clone(&self) -> Output<T> {
        Output(T::default())
    }
}

impl<T> Deref for Output<T> {
    type Target = T;

    fn deref(&self) -> &T {
        &self.0
    }
}

impl<T> DerefMut for Output<T> {
    fn deref_mut(&mut self) -> &mut T {
        &mut self.0
    }
}
